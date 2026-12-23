package smtp

import (
	"context"
	"fmt"
	"io"
	"net/smtp"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSendLeavesOutRepeatedLogin verifies that no error repeats the login when the
// server does. The rest of the reply stays, because it says what went wrong.
//
// A server that does not know a command often quotes it. Some shorten it or change its
// letter case. Others name the password in their own words.
func TestSendLeavesOutRepeatedLogin(t *testing.T) {
	t.Parallel()

	const (
		username = "user@example.com"
		// password has characters that a URL, a Go string and base64 each write in
		// their own way.
		password = `SECRET/pass "word"?~~~`
		// challenge is the text that a CRAM-MD5 client signs.
		challenge = "<1896.697170952@mock.local>"
	)

	plain := b64("\x00" + username + "\x00" + password)
	xoauth2 := b64("user=" + username + "\x01auth=Bearer " + password + "\x01\x01")

	signed, err := smtp.CRAMMD5Auth(username, password).Next([]byte(challenge), true)
	require.NoError(t, err)

	cramMD5 := b64(string(signed))
	digest := strings.TrimPrefix(string(signed), username+" ")

	// tests lists the replies of each AUTH exchange with the end of the error.
	tests := map[string]struct {
		auth    string
		replies []string
		want    string
	}{
		"PLAIN command quoted": {
			auth:    "plain",
			replies: []string{`500 5.5.1 Command unrecognized: "AUTH PLAIN ` + plain + `"`},
			want:    `500 "5.5.1 Command unrecognized: \"AUTH PLAIN [redacted]\""`,
		},
		"PLAIN command quoted in upper case": {
			auth:    "plain",
			replies: []string{"502 unknown command AUTH PLAIN " + strings.ToUpper(plain)},
			want:    `502 "unknown command AUTH PLAIN [redacted]"`,
		},
		"PLAIN command shortened": {
			auth:    "plain",
			replies: []string{"500 5.5.1 Command unrecognized: AUTH PLAIN " + plain[:30] + "..." + plain[len(plain)-10:]},
			want:    `500 "5.5.1 Command unrecognized: AUTH PLAIN [redacted]...[redacted]"`,
		},
		"PLAIN response joined to other text, shortened and in upper case": {
			auth:    "plain",
			replies: []string{"501 bad argument PLAIN/" + strings.ToUpper(plain[:30]) + "..."},
			want:    `501 "bad argument PLAIN/[redacted]..."`,
		},
		"PLAIN password decoded": {
			auth:    "plain",
			replies: []string{"535 5.7.8 Password " + password + " is wrong for " + username},
			want:    `535 "5.7.8 Password [redacted] is wrong for user@example.com"`,
		},
		"PLAIN password broken at its space": {
			auth:    "plain",
			replies: []string{"535-5.7.8 Wrong password " + password[:11] + "\r\n535 " + password[12:]},
			want:    `535 "5.7.8 Wrong password [redacted]"`,
		},
		"PLAIN password broken after its space": {
			auth:    "plain",
			replies: []string{"535-5.7.8 Wrong password " + password[:12] + "\r\n535 " + password[12:]},
			want:    `535 "5.7.8 Wrong password [redacted]"`,
		},
		"PLAIN password with a tab for its space": {
			auth:    "plain",
			replies: []string{"535 5.7.8 Wrong password " + strings.Replace(password, " ", "\t", 1)},
			want:    `535 "5.7.8 Wrong password [redacted]"`,
		},
		"PLAIN password broken inside a word": {
			auth:    "plain",
			replies: []string{"535-5.7.8 Wrong password " + password[:3] + "\r\n535-" + password[3:15] + "\r\n535 " + password[15:]},
			want:    `535 "5.7.8 Wrong password [redacted]"`,
		},
		"PLAIN response alone": {
			auth:    "plain",
			replies: []string{plain},
			want:    `short response: "[redacted]"`,
		},
		"PLAIN reply on several lines": {
			auth:    "plain",
			replies: []string{"535-5.7.8 Not accepted: " + plain + "\r\n535 5.7.8  See https://support.example.com/?p=BadCredentials"},
			want:    `535 "5.7.8 Not accepted: [redacted] 5.7.8 See https://support.example.com/?p=BadCredentials"`,
		},
		"PLAIN reply without the login": {
			auth:    "plain",
			replies: []string{"535 5.7.8 Error: authentication failed: UGFzc3dvcmQ6"},
			want:    `535 "5.7.8 Error: authentication failed: UGFzc3dvcmQ6"`,
		},
		"LOGIN username quoted": {
			auth:    "login",
			replies: []string{"334 VXNlcm5hbWU6", "500 unknown command " + b64(username)},
			want:    `500 "unknown command [redacted]"`,
		},
		"LOGIN password quoted": {
			auth:    "login",
			replies: []string{"334 VXNlcm5hbWU6", "334 UGFzc3dvcmQ6", "500 unknown command " + b64(password)},
			want:    `500 "unknown command [redacted]"`,
		},
		"LOGIN password as another challenge": {
			auth:    "login",
			replies: []string{"334 VXNlcm5hbWU6", "334 UGFzc3dvcmQ6", "334 " + b64(password), "535 5.7.8 Canceled"},
			want:    "unexpected server challenge",
		},
		"CRAM-MD5 response quoted": {
			auth:    "crammd5",
			replies: []string{"334 " + b64(challenge), "500 unknown command " + cramMD5},
			want:    `500 "unknown command [redacted]"`,
		},
		"CRAM-MD5 digest decoded": {
			auth:    "crammd5",
			replies: []string{"334 " + b64(challenge), "535 5.7.8 Digest " + digest + " is wrong for " + username},
			want:    `535 "5.7.8 Digest [redacted] is wrong for user@example.com"`,
		},
		"XOAUTH2 command quoted": {
			auth:    "oauth2",
			replies: []string{"500 unknown command AUTH XOAUTH2 " + xoauth2},
			want:    `500 "unknown command AUTH XOAUTH2 [redacted]"`,
		},
		"XOAUTH2 token named after the challenge": {
			auth:    "oauth2",
			replies: []string{"334 " + b64(`{"status":"400"}`), "535 5.7.8 Token " + password + " has expired"},
			want:    `535 "5.7.8 Token [redacted] has expired"`,
		},
		"XOAUTH2 token shortened": {
			auth:    "oauth2",
			replies: []string{"535 5.7.8 Token " + password[:11] + "... has expired"},
			want:    `535 "5.7.8 Token [redacted]... has expired"`,
		},
		"XOAUTH2 token on two lines": {
			auth:    "oauth2",
			replies: []string{"535-5.7.8 Expired token " + password[:8] + "\r\n535 " + password[8:]},
			want:    `535 "5.7.8 Expired token [redacted]"`,
		},
		"XOAUTH2 command in short pieces": {
			auth:    "oauth2",
			replies: []string{"500-unknown command " + strings.Join(regexp.MustCompile(".{1,5}").FindAllString(xoauth2, -1), "\r\n500-") + "\r\n500 "},
			want:    `500 "unknown command [redacted]"`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newFakeSMTP()
			server.replies["AUTH"] = tt.replies

			rawURL := strings.Replace(testServiceURL, "://", "://"+url.UserPassword(username, password).String()+"@", 1) + "&auth=" + tt.auth
			err := newTestService(t, rawURL, server).Send("Hello", nil)

			require.ErrorIs(t, err, fail(FailAuthenticating, nil))
			assert.EqualError(t, err, "error authenticating: "+tt.want)
		})
	}
}

// TestSendEndlessChallenges verifies that a login ends after two responses when the
// server keeps asking for more, so what a send keeps of the login stays small.
func TestSendEndlessChallenges(t *testing.T) {
	t.Parallel()

	challenge := "334 " + b64("<1896.697170952@mock.local>")

	server := newFakeSMTP()
	server.replies["AUTH"] = []string{challenge, challenge, challenge, "235 2.7.0 Accepted"}

	rawURL := strings.Replace(testServiceURL, "://", "://user:SECRETword@", 1) + "&auth=crammd5"
	err := newTestService(t, rawURL, server).Send("Hello", nil)

	require.ErrorIs(t, err, errUnexpectedServerChallenge)

	// The client cancels the login after its AUTH command and two responses.
	received := server.received()
	require.Len(t, received, 6)
	assert.Equal(t, []string{"*", "QUIT"}, received[4:])
}

// TestSendLeavesOutLoginAfterAuth verifies that no error repeats the login when the
// server names it in its reply to a later command. A caller can still read the reply
// code, and the text beside it leaves out the login too.
func TestSendLeavesOutLoginAfterAuth(t *testing.T) {
	t.Parallel()

	// The session is reset between two recipients.
	const rawURL = "smtp://user:SECRETword@localhost:2525/?fromaddress=sender@example.com&toaddresses=a@example.com,b@example.com&usestarttls=no"

	accepting := newFakeSMTP()
	require.NoError(t, newTestService(t, rawURL, accepting).Send("Hello", nil))

	commands := accepting.received()
	require.Contains(t, commands[1], "AUTH ")

	// steps lists every command after the login of a send that succeeds, so a command
	// that is added later is checked too. DATA gets a second reply after the message.
	steps := map[string]bool{"DATA-END": true}

	for _, command := range commands[2:] {
		verb, _, _ := strings.Cut(command, " ")
		steps[verb] = true
	}

	for step := range steps {
		t.Run(step, func(t *testing.T) {
			t.Parallel()

			server := newFakeSMTP()
			server.replies[step] = []string{"451 4.3.0 No session for SECRETword and " + b64("\x00user\x00SECRETword")}

			err := newTestService(t, rawURL, server).Send("Hello", nil)

			var refused *textproto.Error

			require.ErrorAs(t, err, &refused)
			assert.Equal(t, &textproto.Error{Code: 451, Msg: "4.3.0 No session for [redacted] and [redacted]"}, refused)
			assert.NotContains(t, err.Error(), "SECRET")
		})
	}
}

// TestSendLongReply verifies that an error shows a long reply on one line of at most
// 500 characters when the server refuses the connection or a command before the login.
func TestSendLongReply(t *testing.T) {
	t.Parallel()

	const line = "4.3.2 Try again later. "

	reply := strings.Repeat("421-"+line+"\r\n", 40) + "421 " + line

	for _, step := range []string{"greeting", "EHLO", "STARTTLS"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()

			server := newFakeSMTP("STARTTLS")
			// A client that is refused with EHLO tries HELO next.
			server.replies["HELO"] = []string{reply}
			server.replies[step] = []string{reply}

			if step == "greeting" {
				server.greeting = reply
			}

			rawURL := strings.Replace(testServiceURL, "usestarttls=no", "usestarttls=yes", 1)
			err := newTestService(t, rawURL, server).Send("Hello", nil)

			var refused *textproto.Error

			require.ErrorAs(t, err, &refused)
			assert.Equal(t, 421, refused.Code)
			assert.Len(t, []rune(refused.Msg), 500)
			assert.NotContains(t, refused.Msg, "\n")
		})
	}
}

// TestReplyErrorShortPassword verifies that a password is removed in base64 too when it
// is too short to be found by its parts. The server can change its letter case.
func TestReplyErrorShortPassword(t *testing.T) {
	t.Parallel()

	config := &Config{Password: "abc"}

	for _, sent := range []string{"YWJj", "YWJJ", "ywjj"} {
		err := config.replyError(&textproto.Error{Code: 500, Msg: "unknown command " + sent}, [][]byte{[]byte("abc")})

		assert.Equal(t, &textproto.Error{Code: 500, Msg: "unknown command [redacted]"}, err, "the password was repeated as %q", sent)
	}
}

// TestReplyErrorPasswordWithResponsePart verifies that a password is removed as a whole
// when a part of the response also occurs inside it.
func TestReplyErrorPasswordWithResponsePart(t *testing.T) {
	t.Parallel()

	// The response starts with "user=", which is dXNlcj in base64.
	const password = "SECRET-dXNlcj-SECRET"

	config := &Config{Password: password}
	err := config.replyError(
		&textproto.Error{Code: 535, Msg: "5.7.8 Token " + password + " has expired"},
		[][]byte{[]byte("user=me\x01auth=Bearer " + password + "\x01\x01")},
	)

	assert.Equal(t, &textproto.Error{Code: 535, Msg: "5.7.8 Token [redacted] has expired"}, err)
}

// TestReplyErrorManyParts verifies that a reply stays within 500 characters when the
// placeholders are longer than the parts they replace.
func TestReplyErrorManyParts(t *testing.T) {
	t.Parallel()

	const response = "\x00user\x00SECRETword"

	config := &Config{Password: "SECRETword"}
	err := config.replyError(
		&textproto.Error{Code: 500, Msg: strings.Repeat(b64(response)[:6]+" ", 100)},
		[][]byte{[]byte(response)},
	)

	var refused *textproto.Error

	require.ErrorAs(t, err, &refused)
	assert.Len(t, []rune(refused.Msg), 500)
	assert.NotContains(t, refused.Msg, b64(response)[:6])
}

// TestReplyErrorCutPart verifies that nothing of the login stays at the end of a long
// reply when the cut leaves fewer than 6 characters of it.
func TestReplyErrorCutPart(t *testing.T) {
	t.Parallel()

	const response = "\x00user\x00SECRETword"

	config := &Config{Password: "SECRETword"}
	part := strings.ToUpper(b64(response)[:20])

	// tests maps how many characters of the part come before the cut, which is after
	// 494 characters, to what the error shows for them.
	tests := map[int]string{1: "", 3: "", 5: "", 10: "[redacted]"}

	for size, shown := range tests {
		t.Run(fmt.Sprintf("%d characters", size), func(t *testing.T) {
			t.Parallel()

			start := strings.Repeat(".", 494-size)
			err := config.replyError(&textproto.Error{Code: 500, Msg: start + part + " is wrong"}, [][]byte{[]byte(response)})

			assert.Equal(t, &textproto.Error{Code: 500, Msg: start + shown + " [...]"}, err)
		})
	}
}

// TestReplyErrorCutText verifies that the end of a long reply stays when it holds
// nothing of the login.
func TestReplyErrorCutText(t *testing.T) {
	t.Parallel()

	config := &Config{Password: "SECRETword"}
	text := strings.Repeat(".", 600)
	err := config.replyError(&textproto.Error{Code: 500, Msg: text}, [][]byte{[]byte("\x00user\x00SECRETword")})

	assert.Equal(t, &textproto.Error{Code: 500, Msg: text[:494] + " [...]"}, err)
}

// TestReplyErrorOversized verifies that a reply of more than 64 KiB is left out. The
// reply code stays.
func TestReplyErrorOversized(t *testing.T) {
	t.Parallel()

	config := &Config{Password: "SECRETword"}
	text := "SECRETword" + strings.Repeat(" ", 64<<10-len("SECRETword"))

	assert.Equal(t, &textproto.Error{Code: 554, Msg: "[redacted]"},
		config.replyError(&textproto.Error{Code: 554, Msg: text}, nil))
	assert.Equal(t, &textproto.Error{Code: 554, Msg: "the reply is too long to show"},
		config.replyError(&textproto.Error{Code: 554, Msg: text + " "}, nil))
}

// TestReplyErrorMalformed verifies that the error for a malformed reply leaves out a
// password that it quotes with escapes.
func TestReplyErrorMalformed(t *testing.T) {
	t.Parallel()

	const password = "SECRET\u00a0\"word\"\\"

	config := &Config{Password: password}
	err := config.replyError(textproto.ProtocolError(fmt.Sprintf("short response: %q", "bad "+password)), nil)

	require.EqualError(t, err, `short response: "bad [redacted]"`)

	var malformed textproto.ProtocolError

	require.ErrorAs(t, err, &malformed)
}

// TestReplyErrorKeepsOtherErrors verifies that an error that holds no reply is returned
// as it is, so a caller can still match it.
func TestReplyErrorKeepsOtherErrors(t *testing.T) {
	t.Parallel()

	config := &Config{Password: "EOF"}

	require.NoError(t, config.replyError(nil, nil))

	for _, err := range []error{io.EOF, context.DeadlineExceeded, errWrongHostName} {
		assert.Equal(t, err, config.replyError(err, nil))
	}
}
