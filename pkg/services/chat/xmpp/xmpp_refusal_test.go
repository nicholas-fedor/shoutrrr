package xmpp

import (
	"cmp"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"mellium.im/sasl"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
	"mellium.im/xmpp/stream"
)

// scriptedServer answers a client's login with fixed XML, which covers replies that
// the library's own server cannot send.
type scriptedServer struct {
	// refuse gives the answer to the last message of the login, which the client sent
	// as payload in base64. An empty answer accepts the login.
	refuse func(payload string) string
	// bind gives the answer to the request to bind a resource, which has the given ID.
	bind func(id string) string
	// mechanism is the SASL mechanism the server offers.
	mechanism string
	// password is the password that the client logs in with, or empty for
	// [loginPassword].
	password string
	// header holds the namespaces and addresses in the header of the server's stream. Empty
	// means those of an ordinary server.
	header string
}

// loginPassword is the usual password of the logins to a scripted server.
const loginPassword = "SECRET pw&1"

// acceptLogin accepts a login.
//
// Returns:
//   - string: the empty answer.
func acceptLogin(string) string {
	return ""
}

// refuseBind refuses to bind a resource.
//
// Parameters:
//   - content: the XML inside the answer.
//
// Returns:
//   - func(id string) string: the function that builds the answer to the request.
func refuseBind(content string) func(id string) string {
	return func(id string) string { return "<iq type='error' id='" + id + "'>" + content + "</iq>" }
}

// saslFailure builds the answer that refuses a login.
//
// Parameters:
//   - condition: the name of the condition.
//   - text: the server's own text, which is left out when it is empty.
//
// Returns:
//   - string: the failure element.
func saslFailure(condition, text string) string {
	if text != "" {
		text = "<text xml:lang='en'>" + escapeXML(text) + "</text>"
	}

	return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><" + condition + "/>" + text + "</failure>"
}

// escapeXML escapes text for the content of an element.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the escaped text.
func escapeXML(text string) string {
	var escaped strings.Builder

	_ = xml.EscapeText(&escaped, []byte(text))

	return escaped.String()
}

// proofOf returns the proof in the last message of a SCRAM login.
//
// Parameters:
//   - payload: the message in base64.
//
// Returns:
//   - string: the proof, which is empty for any other message.
func proofOf(payload string) string {
	message, _ := base64.StdEncoding.DecodeString(payload)
	_, proof, _ := strings.Cut(string(message), ",p=")

	return proof
}

// login logs in to the server.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - error: the error of the login.
func (s *scriptedServer) login(t *testing.T) error {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { _ = client.Close() })

	go s.serve(server)

	cfg := newPlaintextConfig()
	cfg.Password = cmp.Or(s.password, loginPassword)

	_, err := newMelliumSession(testContext(t), cfg, client)

	return err
}

// serve answers the client until it closes the connection.
//
// Parameters:
//   - conn: the server end of the connection, which is closed at the end.
func (s *scriptedServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	features := "<mechanisms xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><mechanism>" + s.mechanism + "</mechanism></mechanisms>"
	decoder := xml.NewDecoder(conn)

	for {
		token, err := decoder.Token()
		if err != nil {
			return
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}

		var element struct {
			ID      string `xml:"id,attr"`
			Payload string `xml:",chardata"`
		}

		if start.Name.Local != "stream" {
			if err := decoder.DecodeElement(&element, &start); err != nil {
				return
			}
		}

		var reply string

		switch start.Name.Local {
		case "stream":
			header := cmp.Or(s.header, "xmlns='jabber:client' xmlns:stream='http://etherx.jabber.org/streams' from='localhost'")
			reply = "<stream:stream " + header + " id='1' version='1.0'>" +
				"<stream:features>" + features + "</stream:features>"
		case "auth", "response":
			message, _ := base64.StdEncoding.DecodeString(element.Payload)

			// The first message of a SCRAM login has only the nonce.
			if _, nonce, first := strings.Cut(string(message), ",r="); first && proofOf(element.Payload) == "" {
				challenge := "r=" + nonce + "server,s=c2FsdA==,i=4096"
				reply = "<challenge xmlns='urn:ietf:params:xml:ns:xmpp-sasl'>" + base64.StdEncoding.EncodeToString([]byte(challenge)) + "</challenge>"

				break
			}

			reply = s.refuse(element.Payload)
			if reply == "" {
				reply = "<success xmlns='urn:ietf:params:xml:ns:xmpp-sasl'/>"
				features = "<bind xmlns='urn:ietf:params:xml:ns:xmpp-bind'/>"
				// The client opens a new stream on the same connection.
				decoder = xml.NewDecoder(conn)
			}
		case "iq":
			reply = s.bind(element.ID)
		default:
		}

		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

// TestNewMelliumSessionRefusedLogin verifies that every refused login is reported as
// [ErrAuthenticationFailed], whatever the server's own text says. The texts are those
// that Prosody and ejabberd send. The error shows the text, or the condition without one.
func TestNewMelliumSessionRefusedLogin(t *testing.T) {
	t.Parallel()

	// tests lists answers of a server and the end of the error for each.
	tests := []struct {
		name      string
		mechanism string
		answer    string
		want      string
	}{
		{name: "condition only", mechanism: "PLAIN", answer: saslFailure("not-authorized", ""), want: "not-authorized"},
		{name: "account disabled", mechanism: "PLAIN", answer: saslFailure("account-disabled", ""), want: "account-disabled"},
		{name: "temporary failure", mechanism: "PLAIN", answer: saslFailure("temporary-auth-failure", ""), want: "temporary-auth-failure"},
		{name: "unknown condition", mechanism: "PLAIN", answer: saslFailure("bad-day", ""), want: "undefined-condition"},
		{name: "no condition", mechanism: "PLAIN", answer: "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'/>", want: "undefined-condition"},
		{name: "text over 64 KiB", mechanism: "PLAIN", answer: saslFailure("not-authorized", strings.Repeat("a", 64<<10+1)), want: "not-authorized"},
		{name: "unprintable text", mechanism: "PLAIN", answer: saslFailure("not-authorized", "\u200b"), want: "not-authorized"},
		{
			name: "Prosody with PLAIN", mechanism: "PLAIN",
			answer: saslFailure("not-authorized", "Unable to authorize you with the authentication credentials you've sent."),
			want:   "Unable to authorize you with the authentication credentials you've sent.",
		},
		{name: "Prosody with SCRAM", mechanism: "SCRAM-SHA-256", answer: saslFailure("not-authorized", "Invalid password."), want: "Invalid password."},
		{name: "Prosody with an invalid username", mechanism: "PLAIN", answer: saslFailure("malformed-request", "Invalid username."), want: "Invalid username."},
		{
			name: "text like an error of the parser", mechanism: "PLAIN",
			answer: saslFailure("not-authorized", `xml: "alice" sent `+loginPassword),
			want:   `xml: "alice" sent [redacted]`,
		},
		{
			name: "address with a query", mechanism: "PLAIN",
			answer: saslFailure("not-authorized", "100% sure? See https://example.com/a%20b?a=1&section=2&copy=3"),
			want:   "100% sure? See https://example.com/a%20b?a=1&section=2&copy=3",
		},
		{name: "ejabberd", mechanism: "PLAIN", answer: saslFailure("not-authorized", "Invalid username or password"), want: "Invalid username or password"},
		{
			name: "stream error", mechanism: "PLAIN",
			answer: "<stream:error><not-authorized xmlns='urn:ietf:params:xml:ns:xmpp-streams'/></stream:error>",
			want:   "not-authorized",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := scriptedServer{mechanism: tt.mechanism, refuse: func(string) string { return tt.answer }}
			err := server.login(t)

			require.ErrorIs(t, err, ErrAuthenticationFailed)
			assert.EqualError(t, err, "authentication failed: "+tt.want)
		})
	}
}

// TestNewMelliumSessionUnauthorizedResource verifies that a server that accepts the
// password and then does not authorize the resource counts as a refused login.
func TestNewMelliumSessionUnauthorizedResource(t *testing.T) {
	t.Parallel()

	server := scriptedServer{
		mechanism: "PLAIN",
		refuse:    acceptLogin,
		bind:      refuseBind("<error type='auth'><not-authorized xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'/></error>"),
	}
	err := server.login(t)

	require.ErrorIs(t, err, ErrAuthenticationFailed)
	assert.EqualError(t, err, "authentication failed: not-authorized")
}

// TestNewMelliumSessionRefusedLoginSecrets verifies that a server that repeats the login
// in its own text does not put it into the error. The server knows the password, the
// message that the client sent and the proof that SCRAM sends instead of the password.
func TestNewMelliumSessionRefusedLoginSecrets(t *testing.T) {
	t.Parallel()

	for _, mechanism := range []string{"PLAIN", "SCRAM-SHA-1", "SCRAM-SHA-256"} {
		t.Run(mechanism, func(t *testing.T) {
			t.Parallel()

			var sent, proof string

			server := scriptedServer{mechanism: mechanism, refuse: func(payload string) string {
				sent, proof = payload, proofOf(payload)

				return saslFailure("not-authorized", fmt.Sprintf("Bad password %s in %s with %s for alice", loginPassword, sent, proof))
			}}
			err := server.login(t)

			require.ErrorIs(t, err, ErrAuthenticationFailed)
			require.NotEmpty(t, sent)
			assert.NotContains(t, err.Error(), loginPassword)
			assert.NotContains(t, err.Error(), sent)
			assert.Contains(t, err.Error(), "Bad password [redacted] in [redacted] with")
			assert.Contains(t, err.Error(), "for alice")

			if mechanism != "PLAIN" {
				require.NotEmpty(t, proof)
				assert.NotContains(t, err.Error(), proof)
			}
		})
	}
}

// TestNewMelliumSessionRefusedLoginEncodings verifies that no encoding of the password gets
// into the error. The error shows the condition instead of a text with an encoded password.
func TestNewMelliumSessionRefusedLoginEncodings(t *testing.T) {
	t.Parallel()

	const (
		redacted  = "Bad password [redacted]; for alice"
		condition = "not-authorized"
	)

	// tests lists passwords with the XML that the server writes for each.
	tests := []struct {
		name     string
		password string
		sent     string
		want     string
	}{
		{name: "entity", password: "SECRET&lt;1", sent: "SECRET&amp;lt;1", want: condition},
		{name: "start of an entity", password: "SECRET&hearts", sent: "SECRET&amp;hearts", want: redacted},
		{name: "entity without escapes", password: "SECRET&amp;1", sent: "SECRET&amp;1", want: condition},
		{name: "entity in a malformed password", password: "SECRET<&amp;1", sent: "SECRET&lt;&amp;1", want: condition},
		{name: "HTML entity without a semicolon", password: "SECRET&copy=1", sent: "SECRET&amp;copy=1", want: redacted},
		{name: "number that HTML reads differently", password: "SECRET<&#x80;1", sent: "SECRET&lt;&#x80;1", want: condition},
		{name: "number that XML does not allow", password: "alice&#x1;", sent: "alice&amp;#x1;", want: redacted},
		{name: "encoded space", password: "%20", sent: "%20", want: redacted},
		{name: "element without escapes", password: "SECRET<br/>1", sent: "SECRET<br/>1", want: redacted},
		{
			name: "plain beside an encoded address", password: "SECRET pw", sent: "SECRET\npw at https://example.com/a%20b",
			want: "Bad password [redacted] at https://example.com/a%20b; for alice",
		},
		{name: "white space left out", password: "SECRET  pw&1", sent: "SECRET pw&amp;amp;1", want: condition},
		{name: "white space encoded", password: "SECRET  pw", sent: "SECRET%20%20pw", want: condition},
		{name: "escaped twice", password: "SECRET&1", sent: "SECRET&amp;amp;1", want: condition},
		{name: "escaped twice as numbers", password: `SECRET"'1`, sent: "SECRET&amp;#34;&amp;#x27;1", want: condition},
		{name: "escaped twice in several ways", password: `SECRET"'1`, sent: "SECRET&amp;quot;&amp;#39;1", want: condition},
		{name: "escaped three times", password: `SECRET"&1`, sent: "SECRET&amp;amp;quot;&amp;amp;amp;1", want: condition},
		{name: "escaped four times", password: "SECRET&1", sent: "SECRET&amp;amp;amp;amp;1", want: condition},
		{name: "escaped, then encoded twice for a URL", password: "SECRET&1", sent: "SECRET%2526amp%253B1", want: condition},
		{name: "number that HTML reads differently escaped twice", password: "SECRET<&#x80;1", sent: "SECRET&amp;lt;&amp;#x80;1", want: condition},
		{name: "HTML entity escaped twice", password: "SECRET<&copy;1", sent: "SECRET&amp;lt;&amp;copy;1", want: condition},
		{name: "number replaced as HTML does", password: "SECRET&#x80;1", sent: "SECRET€1", want: condition},
		{name: "escape of a URL beside an encoded space", password: "SECRET %411", sent: "SECRET%20%411", want: condition},
		{name: "entity escaped twice", password: "SECRET&lt;1", sent: "SECRET&amp;amp;lt;1", want: condition},
		{name: "start of an entity escaped twice", password: "SECRET&hearts", sent: "SECRET&amp;amp;hearts", want: condition},
		{name: "encoded for a path", password: "SECRET& +1", sent: "SECRET%26%20+1", want: condition},
		{name: "encoded for a query", password: "SECRET& +1", sent: "SECRET%26+%2B1", want: condition},
		{name: "encoded twice for a URL", password: "SECRET&1", sent: "SECRET%25261", want: condition},
		{name: "escaped, then encoded for a URL", password: `SECRET"'1`, sent: "SECRET%26quot%3B%26%23x27%3B1", want: condition},
		{name: "escaped twice with a line break", password: "SECRET pw&1", sent: "SECRET\npw&amp;amp;1", want: condition},
		{name: "encoded for a path, then escaped", password: "SECRET& 1", sent: "SECRET&amp;amp;%201", want: condition},
		{name: "ampersand at the end", password: "SECRET&", sent: "SECRET&amp;", want: redacted},
		{name: "ampersand at the end escaped twice", password: "SECRET&", sent: "SECRET&amp;amp;", want: condition},
		{name: "percent sign at the end encoded twice", password: "SECRET%", sent: "SECRET%2525", want: condition},
		{
			name: "ampersand at the end beside an encoded address", password: "SECRET&", sent: "SECRET&amp; at https://example.com/a%20b",
			want: "Bad password [redacted] at https://example.com/a%20b; for alice",
		},
		{name: "control character escaped twice", password: "SECRET\u0080&1", sent: "SECRET&amp;#x80;&amp;amp;1", want: condition},
		{name: "control character escaped four times", password: "SECRET\u009f&1", sent: "SECRET&amp;amp;amp;#159;&amp;amp;amp;amp;1", want: condition},
		{name: "control character escaped, then encoded for a URL", password: "SECRET\u009f1", sent: "SECRET%26%23x9F%3B1", want: condition},
		{name: "decoded as a query", password: "SECRET+pw", sent: "SECRET pw", want: condition},
		{name: "plus sign", password: "SECRET+pw", sent: "SECRET+pw", want: redacted},
		{name: "encoded for a path, then twice for a query", password: "SECRET%2B+1", sent: "SECRET%2525252B%252B1", want: condition},
		{name: "decoded twice", password: "SECRET%2526amp;1", sent: "SECRET&amp;1", want: condition},
		{name: "decoded as a query, then escaped", password: "SECRET+<pw", sent: "SECRET &amp;lt;pw", want: condition},
		{name: "one space", password: " ", sent: "&amp;#32;", want: condition},
		{name: "two spaces", password: "  ", sent: "&amp;#32;&amp;#32;", want: condition},
		{name: "tab encoded for a URL", password: "\t", sent: "%09", want: condition},
		{name: "plus sign decoded as a query, then escaped", password: "+", sent: "&amp;#32;", want: condition},
		{name: "encoded space decoded, then escaped", password: "%20", sent: "&amp;#32;", want: condition},
		{name: "one space without an encoding", password: " ", sent: "rejected", want: "Bad password rejected; for alice"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := scriptedServer{password: tt.password, mechanism: "PLAIN", refuse: func(string) string {
				return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><not-authorized/><text>Bad password " + tt.sent + "; for alice</text></failure>"
			}}

			require.EqualError(t, server.login(t), "authentication failed: "+tt.want)
		})
	}
}

// TestNewMelliumSessionServerErrors verifies the errors of a server that does not refuse
// the login itself. They are not reported as [ErrAuthenticationFailed]. The password that
// the server repeats is left out, and the library's errors still match.
func TestNewMelliumSessionServerErrors(t *testing.T) {
	t.Parallel()

	// tests lists servers with the error for each and an error that it matches.
	tests := []struct {
		name   string
		server scriptedServer
		want   string
		target error
	}{
		{
			name: "refused resource",
			server: scriptedServer{refuse: acceptLogin, bind: refuseBind(
				"<error type='cancel'><not-allowed xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'/>" +
					"<text xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'>No session for " + escapeXML(loginPassword) + "</text></error>",
			)},
			want:   "No session for [redacted]",
			target: stanza.Error{Condition: stanza.NotAllowed},
		},
		{
			name:   "refused resource without a reason",
			server: scriptedServer{refuse: acceptLogin, bind: refuseBind("")},
			want:   "undefined-condition",
			target: stanza.Error{Condition: stanza.UndefinedCondition},
		},
		{
			name:   "refused resource without a condition",
			server: scriptedServer{refuse: acceptLogin, bind: refuseBind("<error type='cancel'/>")},
			want:   "undefined-condition",
			target: stanza.Error{Type: stanza.Cancel, Condition: stanza.UndefinedCondition},
		},
		{
			name: "refused resource with an unknown condition",
			server: scriptedServer{refuse: acceptLogin, bind: refuseBind(
				"<error type='cancel'><SECRET xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'/></error>",
			)},
			want:   "undefined-condition",
			target: stanza.Error{Type: stanza.Cancel, Condition: stanza.UndefinedCondition},
		},
		{
			name: "XML version",
			server: scriptedServer{refuse: func(string) string {
				return `<?xml version="` + loginPassword + `"?>`
			}},
			want: "xml: unsupported version [redacted]; only version 1.0 is supported",
		},
		{
			name: "XML encoding",
			server: scriptedServer{refuse: func(string) string {
				return `<?xml version="1.0" encoding="` + loginPassword + `"?>`
			}},
			want: "xml: encoding [redacted] declared but Decoder.CharsetReader is nil",
		},
		{
			name: "address of the answer",
			server: scriptedServer{refuse: acceptLogin, bind: func(id string) string {
				return "<iq type='result' id='" + id + "' from='SECRET-'/>"
			}},
			want: "idna: invalid label [redacted]",
		},
		{
			name: "stream error",
			server: scriptedServer{refuse: func(string) string {
				return "<stream:error><policy-violation xmlns='urn:ietf:params:xml:ns:xmpp-streams'/></stream:error>"
			}},
			want:   "policy-violation",
			target: stream.PolicyViolation,
		},
		{
			name: "stream error with an unknown condition",
			server: scriptedServer{refuse: func(string) string {
				return "<stream:error><SECRET xmlns='urn:ietf:params:xml:ns:xmpp-streams'/></stream:error>"
			}},
			want:   "undefined-condition",
			target: stream.Error{Err: "SECRET"},
		},
		{
			name: "text without escapes",
			server: scriptedServer{refuse: func(string) string {
				return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><not-authorized/><text>Bad password " + loginPassword + "; for alice</text></failure>"
			}},
			want: "XML syntax error on line 1: invalid character entity [redacted]",
		},
		{
			name: "text with an element",
			server: scriptedServer{refuse: func(string) string {
				return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><not-authorized/><text>Bad password a<SECRET>1</text></failure>"
			}},
			want: "XML syntax error on line 1: element [redacted]",
		},
		{
			name: "text with an invalid element name",
			server: scriptedServer{refuse: func(string) string {
				return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><not-authorized/><text>Bad password a<1SECRET></text></failure>"
			}},
			want: "XML syntax error on line 1: invalid XML name [redacted]",
		},
		{
			name: "malformed end of an element",
			server: scriptedServer{refuse: func(string) string {
				return "<failure xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><not-authorized/></failure x>"
			}},
			want: "XML syntax error on line 1: invalid characters between [redacted]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.server.mechanism = "PLAIN"
			err := tt.server.login(t)

			require.EqualError(t, err, "negotiating XMPP session: "+tt.want)
			require.NotErrorIs(t, err, ErrAuthenticationFailed)

			if tt.target != nil {
				require.ErrorIs(t, err, tt.target)
			}
		})
	}
}

// TestMelliumSessionSendToRoomRefusedSecrets verifies that a room that repeats a password
// in its refusal does not put it into the error. The room's own password and that of the
// login are both left out. The error keeps the room's condition.
func TestMelliumSessionSendToRoomRefusedSecrets(t *testing.T) {
	t.Parallel()

	// tests lists passwords of the room with its text and the end of the error for each.
	tests := []struct {
		name     string
		password string
		text     string
		want     string
	}{
		{
			name: "plain", password: "room&1", text: "Wrong password room&1 for alice with " + testPassword,
			want: "Wrong password [redacted] for alice with [redacted]",
		},
		{name: "encoded", password: "room&1", text: "Wrong password room&amp;1 for alice", want: "not-authorized"},
		{name: "decoded as a query", password: "room+pw", text: "Wrong password room pw for alice", want: "not-authorized"},
		{name: "control character", password: "room\u00801", text: "Wrong password room&#x80;1 for alice", want: "not-authorized"},
		{name: "one space", password: " ", text: "Wrong password &#32; for alice", want: "not-authorized"},
		{name: "two spaces", password: "  ", text: "Wrong password &#32;&#32; for alice", want: "not-authorized"},
		{name: "no password", password: "", text: "Wrong password &#32; for alice", want: "Wrong password &#32; for alice"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, session := startFakeServer(t, newPlaintextConfig())

			srv.refuseText.Store(&tt.text)
			srv.refuseJoin.Store(true)

			err := session.SendToRoom(testContext(t), testRoom, "bot", tt.password, "Deploy finished")

			var refusal stanza.Error
			require.ErrorAs(t, err, &refusal)
			assert.Equal(t, stanza.NotAuthorized, refusal.Condition)
			assert.EqualError(t, err, "joining MUC "+testRoom+": "+tt.want)
		})
	}
}

// TestMelliumSessionStreamEndedSecrets verifies that a server that repeats the password of a
// room when it ends the stream does not put it into an error. The session keeps the reason,
// so the waiting join, a later join, a leave and a chat message all return it.
func TestMelliumSessionStreamEndedSecrets(t *testing.T) {
	t.Parallel()

	const roomPassword = "ROOM-"

	// tests lists what the server sends instead of an answer with the reason for each.
	tests := []struct {
		name string
		sent string
		want string
	}{
		{
			name: "text of a stream error",
			sent: "<stream:error><policy-violation xmlns='urn:ietf:params:xml:ns:xmpp-streams'/>" +
				"<text xmlns='urn:ietf:params:xml:ns:xmpp-streams'>Wrong password " + roomPassword + "</text></stream:error>",
			want: "policy-violation",
		},
		{
			name: "condition of a stream error",
			sent: "<stream:error><" + roomPassword + " xmlns='urn:ietf:params:xml:ns:xmpp-streams'/></stream:error>",
			want: "undefined-condition",
		},
		{
			name: "host of a stream error",
			sent: "<stream:error><see-other-host xmlns='urn:ietf:params:xml:ns:xmpp-streams'>" + roomPassword +
				"</see-other-host></stream:error>",
			want: "see-other-host",
		},
		{
			name: "text without escapes",
			sent: "<message><body>Wrong password a&" + roomPassword + "; for alice</body></message>",
			want: "XML syntax error on line 1: invalid character entity [redacted]",
		},
		{
			name: "address of a presence",
			sent: "<presence from='" + roomPassword + "'/>",
			want: "reading a presence: idna: invalid label [redacted]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clientConn, serverConn := net.Pipe()
			srv := newFakeServer(t, serverConn)
			srv.silentJoin.Store(true)

			session, err := newMelliumSession(t.Context(), newPlaintextConfig(), clientConn)
			require.NoError(t, err)

			joined := make(chan error, 1)

			go func() { joined <- session.SendToRoom(testContext(t), testRoom, "nick", roomPassword, "hello") }()

			srv.waitForPresences(t, 1)

			_, err = serverConn.Write([]byte(tt.sent))
			require.NoError(t, err)

			occupant := jid.MustParse(testRoom + "/nick")

			for _, err := range []error{
				<-joined,
				session.SendToRoom(testContext(t), testRoom, "nick", roomPassword, "hello"),
				session.(*melliumSession).leaveRoom(testContext(t), occupant),
				session.SendChat(testContext(t), "bob@localhost", "hello"),
			} {
				require.ErrorIs(t, err, errStreamEnded)
				assert.NotContains(t, err.Error(), roomPassword)
				assert.True(t, strings.HasSuffix(err.Error(), "the XMPP stream ended: "+tt.want), err.Error())
			}

			_ = session.Close()

			<-srv.done
		})
	}
}

// TestServerErrorOverlappingPasswords verifies that no part of an encoded password of a room
// gets into the error when the password of the login is a part of that text.
func TestServerErrorOverlappingPasswords(t *testing.T) {
	t.Parallel()

	// tests lists passwords with the text of the room for each.
	tests := []struct {
		name  string
		login string
		room  string
		text  string
	}{
		{name: "start of the password", login: "SECRET", room: "SECRET&1", text: "Wrong password SECRET&amp;1"},
		{name: "part of the encoding", login: "amp", room: "SECRET&1", text: "Wrong password SECRET&amp;1"},
		{name: "part of the encoding with spaces", login: "amp      ", room: "SECRET&1", text: "Wrong password SECRET&amp;1"},
		{name: "longer than the password", login: "&amp;", room: "S&1", text: "Wrong password S&amp;1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			login := credentials{password: tt.login}
			err := login.serverError(stanza.Error{Condition: stanza.NotAuthorized, Text: map[string]string{"": tt.text}}, tt.room)

			assert.EqualError(t, err, "not-authorized")
		})
	}
}

// TestServerErrorLongText verifies that an error shows the condition instead of more than
// 64 KiB of text. The texts of all languages count together. Shorter text is cut to 500
// characters.
func TestServerErrorLongText(t *testing.T) {
	t.Parallel()

	const half = 32 << 10

	// tests lists the texts of a refusal with the length of the error for each.
	tests := []struct {
		name  string
		texts map[string]string
		want  int
	}{
		{name: "at the limit", texts: map[string]string{"": strings.Repeat("a", 2*half)}, want: 500},
		{name: "one text", texts: map[string]string{"": strings.Repeat("a", 2*half+1)}, want: len("gone")},
		{
			name:  "two languages",
			texts: map[string]string{"en": strings.Repeat("a", half), "de": strings.Repeat("b", half+1)},
			want:  len("gone"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			login := credentials{password: loginPassword}
			err := login.serverError(stanza.Error{Condition: stanza.Gone, Text: tt.texts})

			assert.Equal(t, tt.want, utf8.RuneCountInString(err.Error()))
		})
	}
}

// TestNewMelliumSessionStreamHeader verifies that the errors about the header of the
// server's stream leave out what the server sent and keep the rest.
func TestNewMelliumSessionStreamHeader(t *testing.T) {
	t.Parallel()

	const (
		streams  = "xmlns:stream='http://etherx.jabber.org/streams' "
		location = "xmpp: stream location [redacted] does not match previously set location localhost"
		origin   = "xmpp: stream origin [redacted] does not match previously set origin alice@localhost/shoutrrr"
		xmlns    = "expected jabber:client or jabber:server for default namespace, got [redacted]: invalid-namespace"
		element  = "expected stream open element {http://etherx.jabber.org/streams stream}, got [redacted]: invalid-namespace"
	)

	// tests lists headers with the error for each.
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "server", header: streams + "xmlns='jabber:client' from='SECRET.example.com'", want: location},
		{name: "client", header: streams + "xmlns='jabber:client' from='localhost' to='SECRET@localhost'", want: origin},
		{name: "namespace", header: streams + "xmlns='SECRET'", want: xmlns},
		{name: "namespace like the error", header: streams + "xmlns='SECRET got SECRET: invalid-namespace SECRET'", want: xmlns},
		{name: "element", header: "xmlns:stream='SECRET'", want: element},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := scriptedServer{header: tt.header, mechanism: "PLAIN"}
			err := server.login(t)

			require.NotErrorIs(t, err, ErrAuthenticationFailed)
			assert.EqualError(t, err, "negotiating XMPP session: "+tt.want)
		})
	}
}

// TestNewMelliumSessionRefusedHeaderText verifies that a refusal keeps its kind when the
// server's own text looks like an error about the header.
func TestNewMelliumSessionRefusedHeaderText(t *testing.T) {
	t.Parallel()

	const text = "expected another password, got this one: invalid-namespace"

	login := scriptedServer{mechanism: "PLAIN", refuse: func(string) string { return saslFailure("not-authorized", text) }}
	require.EqualError(t, login.login(t), "authentication failed: "+text)

	bind := scriptedServer{mechanism: "PLAIN", refuse: acceptLogin, bind: refuseBind(
		"<error type='cancel'><conflict xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'/>" +
			"<text xmlns='urn:ietf:params:xml:ns:xmpp-stanzas'>" + text + "</text></error>",
	)}
	err := bind.login(t)

	require.EqualError(t, err, "negotiating XMPP session: "+text)

	var refusal stanza.Error
	require.ErrorAs(t, err, &refusal)
}

// TestStanzaErrorCondition verifies the condition of a refusal without one, as a value
// from a room and as a pointer from binding a resource. The library's error is not changed.
func TestStanzaErrorCondition(t *testing.T) {
	t.Parallel()

	text := map[string]string{"": "Go away"}
	bound := &stanza.Error{Text: text}

	for _, err := range []error{stanza.Error{Text: text}, bound} {
		refusal, ok := stanzaError(err)

		require.True(t, ok)
		assert.Equal(t, stanza.Error{Condition: stanza.UndefinedCondition, Text: text}, refusal)
	}

	assert.Empty(t, bound.Condition)
}

// TestServerErrorRoomParser verifies that a room's answer that the parser cannot read does
// not put a password into the error. The error has other text before that of the parser.
func TestServerErrorRoomParser(t *testing.T) {
	t.Parallel()

	answer := `<presence type="error"><error type="auth"><?xml version="room&1"?></error></presence>`
	_, err := readPresenceError(xml.NewDecoder(strings.NewReader(answer)))
	login := credentials{password: loginPassword, messages: nil}

	require.EqualError(
		t, login.serverError(err, "room&1"),
		"decoding the stanza error: xml: unsupported version [redacted]; only version 1.0 is supported",
	)
}

// TestParserErrorIterationCount verifies that the error about the iteration count of a SCRAM
// challenge leaves out what the server sent as the count.
func TestParserErrorIterationCount(t *testing.T) {
	t.Parallel()

	client := sasl.NewClient(sasl.ScramSha256, sasl.Credentials(func() ([]byte, []byte, []byte) {
		return []byte("alice"), []byte(loginPassword), nil
	}))

	_, _, err := client.Step(nil)
	require.NoError(t, err)

	_, _, err = client.Step([]byte("i=" + loginPassword))
	require.ErrorContains(t, err, loginPassword)
	assert.EqualError(t, parserError(err), "strconv.Atoi: parsing [redacted]: invalid syntax")
}

// TestParserErrorUnchanged verifies that an error without a quote from the server's XML is
// returned as it is. An error of another package keeps the names that it quotes.
func TestParserErrorUnchanged(t *testing.T) {
	t.Parallel()

	require.NoError(t, parserError(nil))

	for _, err := range []error{
		errors.New("xml: cannot use RawToken from UnmarshalXML method"),
		errors.New(`x509: cannot verify candidate authority certificate "Example CA"`),
		&xml.SyntaxError{Msg: "unexpected EOF", Line: 1},
	} {
		assert.Equal(t, err, parserError(err))
	}
}
