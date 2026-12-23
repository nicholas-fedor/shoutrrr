package telegram

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/jarcoal/httpmock"
	"github.com/mattn/go-colorable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/prompt"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Fixtures for the generator tests.
const (
	// generatorToken is the bot token the generator tests type in.
	generatorToken = `0:MockToken`
	// generatorAPIBase is the Telegram API base URL for generatorToken.
	generatorAPIBase = "https://api.telegram.org/bot" + generatorToken + "/"
	// botInfoBody is a getMe reply for a bot named mockbot.
	botInfoBody = `{"ok":true,"result":{"id":1,"is_bot":true,"username":"mockbot"}}`
)

// errUnexpectedRequest answers a request that no test responder matches.
var errUnexpectedRequest = errors.New("unexpected request to the Telegram API")

// botInfoResponder answers getMe with a bot named mockbot.
var botInfoResponder = httpmock.NewJsonResponderOrPanic(http.StatusOK, &apiReply[User]{
	OK:     new(true),
	Result: User{ID: 1, IsBot: true, Username: "mockbot"},
})

// activateTelegramMock routes the default HTTP transport to httpmock for the
// rest of the test. The generator builds its own clients on
// http.DefaultTransport, so these tests cannot inject a client and must not run
// in parallel.
//
// Parameters:
//   - t: the test that owns the mock.
func activateTelegramMock(t *testing.T) {
	t.Helper()

	httpmock.Activate(t)
}

// newTestGenerator returns a generator that reads the given input lines and
// writes its output, without color codes, to output.
//
// Parameters:
//   - input: the lines the user types, in order.
//   - output: receives the generator's output.
//
// Returns:
//   - *Generator: the generator.
func newTestGenerator(input []string, output *bytes.Buffer) *Generator {
	var reader strings.Builder

	for _, line := range input {
		reader.WriteString(line + "\n")
	}

	return &Generator{
		Reader: strings.NewReader(reader.String()),
		Writer: colorable.NewNonColorable(output),
	}
}

// TestGeneratorBuildsURLFromUpdates verifies that the generator reports the
// updates it receives and builds a URL with the chat a message came from.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorBuildsURLFromUpdates(t *testing.T) {
	activateTelegramMock(t)

	httpmock.RegisterResponder(http.MethodGet, generatorAPIBase+"getMe", botInfoResponder)
	httpmock.RegisterResponder(http.MethodPost, generatorAPIBase+"getUpdates", httpmock.NewJsonResponderOrPanic(http.StatusOK, &apiReply[[]Update]{
		OK: new(true),
		Result: []Update{
			{
				ChatMemberUpdate: &ChatMemberUpdate{
					Chat:          &Chat{Type: `channel`, Title: `mockChannel`},
					OldChatMember: &ChatMember{Status: `kicked`},
					NewChatMember: &ChatMember{Status: `administrator`},
				},
			},
			{
				Message: &Message{
					Text: "hi!",
					From: &User{Username: `mockUser`},
					Chat: &Chat{Type: `private`, ID: 667, Username: `mockUser`},
				},
			},
			{
				Message: &Message{
					Text: "hello",
					Chat: &Chat{Type: `group`, ID: -100, Title: `100% Club`},
				},
			},
		},
	}))

	var output bytes.Buffer

	config, err := newTestGenerator([]string{generatorToken, "no"}, &output).Generate(&Service{}, nil, nil)

	require.NoError(t, err, "output:\n%s", output.String())
	require.NotNil(t, config)
	assert.Equal(t, `telegram://0:MockToken@telegram?chats=667%2C-100&preview=No`, config.GetURL().String())

	assert.Contains(t, output.String(), `Got a bot chat member update for mockChannel, status was changed from kicked to administrator`)
	assert.Contains(t, output.String(), `Got 2 chat ID(s) so far. Want to add some more?`)
	assert.Contains(t, output.String(), `Selected chats:`)
	assert.Contains(t, output.String(), `667 (private) @mockUser`)
	assert.Contains(t, output.String(), `Added new chat 100% Club!`)
}

// TestGeneratorReportsAPIFailures verifies that the generator returns an error
// naming the failed step when Telegram answers with an error status.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorReportsAPIFailures(t *testing.T) {
	badGateway := httpmock.NewStringResponder(http.StatusBadGateway, "<html>Bad Gateway</html>")

	// tests lists getMe and getUpdates responders with the step the error should
	// name.
	tests := []struct {
		name       string
		getMe      httpmock.Responder
		getUpdates httpmock.Responder
		wantStep   string
	}{
		{name: "bot info", getMe: badGateway, getUpdates: badGateway, wantStep: "getting bot info"},
		{name: "updates", getMe: botInfoResponder, getUpdates: badGateway, wantStep: "getting updates"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activateTelegramMock(t)

			httpmock.RegisterResponder(http.MethodGet, generatorAPIBase+"getMe", tt.getMe)
			httpmock.RegisterResponder(http.MethodPost, generatorAPIBase+"getUpdates", tt.getUpdates)

			var output bytes.Buffer

			_, err := newTestGenerator([]string{generatorToken}, &output).Generate(&Service{}, nil, nil)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantStep)
		})
	}
}

// TestGeneratorChatSelectionInput verifies how the generator reads the answer
// to its question about adding more chats. Input that ends finishes the
// selection with the chats chosen, while a failed read fails the generation.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorChatSelectionInput(t *testing.T) {
	updates := httpmock.NewJsonResponderOrPanic(http.StatusOK, &apiReply[[]Update]{
		OK: new(true),
		Result: []Update{{
			Message: &Message{
				Text: "hi!",
				Chat: &Chat{Type: `private`, ID: 667, Username: `mockUser`},
			},
		}},
	})

	// tests lists the input after the token, with the error the generation
	// should return.
	tests := []struct {
		name    string
		after   io.Reader
		wantErr error
	}{
		{name: "input ends", after: strings.NewReader("")},
		{name: "read fails", after: iotest.ErrReader(io.ErrUnexpectedEOF), wantErr: io.ErrUnexpectedEOF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activateTelegramMock(t)

			httpmock.RegisterResponder(http.MethodGet, generatorAPIBase+"getMe", botInfoResponder)
			httpmock.RegisterResponder(http.MethodPost, generatorAPIBase+"getUpdates", updates)

			gen := &Generator{
				Reader: io.MultiReader(strings.NewReader(generatorToken+"\n"), tt.after),
				Writer: io.Discard,
			}

			config, err := gen.Generate(&Service{}, nil, nil)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, "selecting chats")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, `telegram://0:MockToken@telegram?chats=667&preview=No`, config.GetURL().String())
		})
	}
}

// TestGeneratorStopsWithoutToken verifies that the generator fails before
// contacting Telegram when the input ends before a token is given.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorStopsWithoutToken(t *testing.T) {
	activateTelegramMock(t)
	// httpmock counts only requests that reach a responder, so an unmatched
	// request needs one for the call count to include it.
	httpmock.RegisterNoResponder(httpmock.NewErrorResponder(errUnexpectedRequest))

	gen := &Generator{Reader: strings.NewReader(""), Writer: io.Discard}

	_, err := gen.Generate(&Service{}, nil, nil)

	require.ErrorIs(t, err, prompt.ErrInputClosed)
	assert.Zero(t, httpmock.GetTotalCallCount())
}

// TestGeneratorPropertyKeys verifies that a property the generator does not
// read, or an apiurl or skiptlsverify it cannot use, fails before any question or
// request. The properties it reads match in any case.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorPropertyKeys(t *testing.T) {
	activateTelegramMock(t)
	httpmock.RegisterNoResponder(httpmock.NewErrorResponder(errUnexpectedRequest))

	var output bytes.Buffer

	gen := &Generator{Reader: strings.NewReader(""), Writer: &output}

	for _, props := range []map[string]string{
		{"token": generatorToken, "apiurll": "x"},
		{"apiurl": "ftp://example.com"},
		{"skiptlsverify": "maybe"},
	} {
		output.Reset()

		_, err := gen.Generate(&Service{}, props, nil)
		require.ErrorIs(t, err, types.ErrInvalidProp, props)
		assert.Empty(t, output.String(), "nothing is asked before the properties are checked")
	}

	assert.Zero(t, httpmock.GetTotalCallCount())

	// A token given as TOKEN answers the token question, so the generator asks
	// Telegram for the bot's details instead of waiting for input.
	gen = &Generator{Reader: strings.NewReader(""), Writer: io.Discard}

	_, err := gen.Generate(&Service{}, map[string]string{"TOKEN": generatorToken}, nil)
	require.Error(t, err)
	assert.Equal(t, 1, httpmock.GetTotalCallCount())
}

// TestGeneratorRejectsArgs verifies that the generator, which reads no
// arguments, rejects one with types.ErrInvalidArgs before it asks anything.
func TestGeneratorRejectsArgs(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	gen := &Generator{Reader: strings.NewReader(""), Writer: &output}

	_, err := gen.Generate(&Service{}, nil, []string{"extra"})
	require.ErrorIs(t, err, types.ErrInvalidArgs)
	assert.Empty(t, output.String(), "nothing is asked before the arguments are checked")
}

// TestGeneratorUsesAPIURL verifies that an apiurl property sends the
// generator's requests to that Bot API server and stores it in the generated
// URL, and that an invalid one fails before any request.
//
//nolint:paralleltest // httpmock replaces the shared http.DefaultTransport.
func TestGeneratorUsesAPIURL(t *testing.T) {
	activateTelegramMock(t)

	const apiBase = "http://localhost:8081/bot" + generatorToken + "/"

	httpmock.RegisterResponder(http.MethodGet, apiBase+"getMe", botInfoResponder)
	httpmock.RegisterResponder(http.MethodPost, apiBase+"getUpdates", httpmock.NewJsonResponderOrPanic(http.StatusOK, &apiReply[[]Update]{
		OK: new(true),
		Result: []Update{{
			Message: &Message{
				Text: "hi!",
				From: &User{Username: `mockUser`},
				Chat: &Chat{Type: `private`, ID: 667, Username: `mockUser`},
			},
		}},
	}))

	var output bytes.Buffer

	props := map[string]string{"apiurl": "http://localhost:8081"}
	config, err := newTestGenerator([]string{generatorToken, "no"}, &output).Generate(&Service{}, props, nil)

	require.NoError(t, err, "output:\n%s", output.String())
	assert.Equal(
		t,
		`telegram://0:MockToken@telegram?apiurl=http%3A%2F%2Flocalhost%3A8081&chats=667&preview=No`,
		config.GetURL().String(),
	)

	calls := httpmock.GetTotalCallCount()

	_, err = newTestGenerator([]string{generatorToken}, &output).Generate(&Service{}, map[string]string{"apiurl": "ftp://x"}, nil)
	require.ErrorIs(t, err, ErrInvalidAPIURL)
	assert.Equal(t, calls, httpmock.GetTotalCallCount(), "an invalid API URL must fail before any request")
}

// TestGeneratorRefusesRedirects verifies that the generator does not follow a
// Bot API server's redirect to another host, which would carry the bot token
// in the redirected request and in its Referer. It covers the client that
// fetches the bot info and the long-poll client. The redirect names the
// server as localhost, which is another host name for it. A followed redirect
// then reaches the same server.
//
//nolint:paralleltest // Gets replies without a body through http.DefaultTransport, which another test's server.Close can break.
func TestGeneratorRefusesRedirects(t *testing.T) {
	// tests lists the Bot API method the server redirects.
	tests := []struct {
		name     string
		redirect string
	}{
		{name: "bot info", redirect: "/getMe"},
		{name: "updates", redirect: "/getUpdates"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var redirected atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				host, port, err := net.SplitHostPort(req.Host)
				if err != nil || host == "localhost" {
					redirected.Add(1)
					http.NotFound(w, req)

					return
				}

				switch {
				case strings.HasSuffix(req.URL.Path, tt.redirect):
					target := "http://" + net.JoinHostPort("localhost", port) + req.URL.RequestURI()
					http.Redirect(w, req, target, http.StatusTemporaryRedirect)
				case strings.HasSuffix(req.URL.Path, "/getMe"):
					_, _ = io.WriteString(w, botInfoBody)
				default:
					http.NotFound(w, req)
				}
			}))
			t.Cleanup(server.Close)

			var output bytes.Buffer

			_, err := newTestGenerator([]string{generatorToken}, &output).
				Generate(&Service{}, map[string]string{"apiurl": server.URL}, nil)

			require.ErrorIs(t, err, httpclient.ErrRedirectRefused, "output:\n%s", output.String())
			assert.Zero(t, redirected.Load(), "the redirect must not be followed")
		})
	}
}

// TestGeneratorSkipTLSVerify verifies the skiptlsverify property against a Bot
// API server whose certificate cannot be verified. With it, the generator
// skips verification for its requests, says so, and stores the setting in the
// generated URL. Without it, generation fails at the first request. An invalid
// value fails before any request.
func TestGeneratorSkipTLSVerify(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)

		switch {
		case strings.HasSuffix(req.URL.Path, "/getMe"):
			_, _ = io.WriteString(w, botInfoBody)
		case strings.HasSuffix(req.URL.Path, "/getUpdates"):
			_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":1,"message":{"text":"hi!",`+
				`"from":{"username":"mockUser"},"chat":{"type":"private","id":667,"username":"mockUser"}}}]}`)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)

	var output bytes.Buffer

	props := map[string]string{"apiurl": server.URL, "skiptlsverify": "yes"}
	config, err := newTestGenerator([]string{generatorToken, "no"}, &output).Generate(&Service{}, props, nil)

	require.NoError(t, err, "output:\n%s", output.String())
	assert.Equal(t,
		"telegram://0:MockToken@telegram?apiurl="+url.QueryEscape(server.URL)+"&chats=667&preview=No&skiptlsverify=Yes",
		config.GetURL().String())
	assert.Contains(t, output.String(), "Skipping TLS certificate verification")

	_, err = newTestGenerator([]string{generatorToken}, &output).Generate(&Service{}, map[string]string{"apiurl": server.URL}, nil)
	require.Error(t, err, "the server's certificate cannot be verified")

	calls := requests.Load()

	_, err = newTestGenerator([]string{generatorToken}, &output).
		Generate(&Service{}, map[string]string{"apiurl": server.URL, "skiptlsverify": "maybe"}, nil)
	require.ErrorIs(t, err, format.ErrInvalidBoolValue)
	assert.Equal(t, calls, requests.Load(), "an invalid skiptlsverify must fail before any request")
}
