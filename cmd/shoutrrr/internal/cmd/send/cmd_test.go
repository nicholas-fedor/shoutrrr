package send

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// result holds what a run of the command wrote and returned.
type result struct {
	// stdout is what the command wrote to stdout.
	stdout string
	// stderr is what the command wrote to stderr.
	stderr string
	// err is the error the command returned.
	err error
}

// errDelivery is a service error for the report tests.
var errDelivery = errors.New("delivery refused")

// execute runs the send command with the arguments and stdin. No environment
// variables are set.
func execute(t *testing.T, args []string, stdin string) result {
	t.Helper()

	command := NewCommand(func(string) (string, bool) { return "", false })

	var stdout, stderr bytes.Buffer

	// Cobra reads the process's own arguments when given nil, so the command
	// always gets a list.
	command.SetArgs(append([]string{}, args...))
	command.SetIn(strings.NewReader(stdin))
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SilenceErrors = true
	command.SilenceUsage = true

	err := command.ExecuteContext(t.Context())

	return result{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

// newWebhook starts a server that answers every request with the given status.
// It passes each request's body to the returned channel.
func newWebhook(t *testing.T, status int) (string, <-chan string) {
	t.Helper()

	bodies := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body bytes.Buffer

		_, _ = body.ReadFrom(request.Body)
		bodies <- body.String()

		writer.WriteHeader(status)
	}))
	t.Cleanup(server.Close)

	return "generic+" + server.URL + "/hook", bodies
}

// TestResolve verifies that the URL and message come from flags, positional
// arguments, or environment variables. Stdin holds the message when the URL comes
// from the environment.
func TestResolve(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		env     map[string]string
		wantErr string
		wantMsg string
	}{
		{name: "positional URL and message", args: []string{"logger://", "hello"}, wantMsg: "hello"},
		{name: "flags", args: []string{"--url", "logger://", "--message", "hello"}, wantMsg: "hello"},
		{name: "an argument after the url flag is the message", args: []string{"-u", "logger://", "hello"}, wantMsg: "hello"},
		{
			name:    "message from the environment",
			env:     map[string]string{"SHOUTRRR_URL": "logger://", "SHOUTRRR_MESSAGE": "from env"},
			wantMsg: "from env",
		},
		{
			name:    "a positional message takes precedence over the environment",
			args:    []string{"logger://", "from arg"},
			env:     map[string]string{"SHOUTRRR_MESSAGE": "from env"},
			wantMsg: "from arg",
		},
		{
			name:    "a URL from the environment reads the message from stdin",
			env:     map[string]string{"SHOUTRRR_URL": "logger://"},
			wantMsg: stdinMessage,
		},
		{name: "no URL", wantErr: "no service URL given"},
		{name: "no message", args: []string{"logger://"}, wantErr: "no message given"},
		{name: "an argument with no flag left", args: []string{"-u", "logger://", "-m", "hi", "extra"}, wantErr: "no flag left to fill"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lookup := func(key string) (string, bool) {
				value, ok := tc.env[key]

				return value, ok
			}

			command := NewCommand(lookup)
			require.NoError(t, command.ParseFlags(tc.args))

			err := resolve(command, command.Flags().Args(), lookup)
			if tc.wantErr != "" {
				require.ErrorIs(t, err, options.ErrUsage)
				require.ErrorContains(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)

			message, err := command.Flags().GetString(flagMessage)
			require.NoError(t, err)
			assert.Equal(t, tc.wantMsg, message)
		})
	}
}

// TestSendDelivers verifies that the message reaches the service from an argument
// or from stdin. A URL given twice is sent to once.
//
//nolint:paralleltest // Gets replies without a body through http.DefaultTransport, which another test's server.Close can break.
func TestSendDelivers(t *testing.T) {
	tests := []struct {
		name     string
		args     func(url string) []string
		stdin    string
		wantBody string
	}{
		{
			name:     "message argument",
			args:     func(url string) []string { return []string{url, "hello"} },
			wantBody: "hello",
		},
		{
			name:     "message from stdin",
			args:     func(url string) []string { return []string{url, "-"} },
			stdin:    "piped text",
			wantBody: "piped text",
		},
		{
			name:     "a URL given twice is sent once",
			args:     func(url string) []string { return []string{"-u", url, "-u", url, "-m", "once"} },
			wantBody: "once",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			url, bodies := newWebhook(t, http.StatusOK)

			got := execute(t, tc.args(url), tc.stdin)
			require.NoError(t, got.err)
			assert.Empty(t, got.stdout)
			assert.Equal(t, "WARN sending without TLS service=generic\n", got.stderr,
				"a send without --verbose writes only warnings")
			assert.Equal(t, tc.wantBody, <-bodies)
			assert.Empty(t, bodies, "no second request")
		})
	}
}

// TestSendReportsFailures verifies that a send fails with ErrSend naming every
// service that failed by the position its URL was first given, while the others
// are still sent. The repeated URL is sent to once and still counts as a
// position.
//
//nolint:paralleltest // Gets replies without a body through http.DefaultTransport, which another test's server.Close can break.
func TestSendReportsFailures(t *testing.T) {
	good, goodBodies := newWebhook(t, http.StatusOK)
	bad, _ := newWebhook(t, http.StatusInternalServerError)

	got := execute(t, []string{"-u", bad, "-u", good, "-u", good, "-u", bad + "2", "-m", "hi"}, "")
	require.ErrorIs(t, got.err, options.ErrSend)
	require.ErrorContains(t, got.err, "for 2 of 3 service(s)")
	require.ErrorContains(t, got.err, "URL 1 (generic)")
	require.ErrorContains(t, got.err, "URL 4 (generic)")
	assert.NotContains(t, got.err.Error(), "URL 2")
	assert.NotContains(t, got.err.Error(), "URL 3")
	assert.Equal(t, "hi", <-goodBodies)
	assert.Empty(t, goodBodies, "the repeated URL is sent to once")
}

// TestSendRejectsInvalidURL verifies that a URL no service accepts fails with
// ErrConfig before anything is sent. The error names the URL by the position it
// was first given, counted from 1 as failed sends are. It leaves the URL out.
func TestSendRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "only URL",
			args: []string{"discord://SECRETtoken@not-a-snowflake", "hi"},
			want: "invalid service URL: URL 1: ",
		},
		{
			name: "after a repeated URL",
			args: []string{"-u", "logger://", "-u", "logger://", "-u", "nope://SECRETtoken", "-m", "hi"},
			want: "invalid service URL: URL 3: ",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := execute(t, tc.args, "")
			require.ErrorIs(t, got.err, options.ErrConfig)
			require.ErrorContains(t, got.err, tc.want)
			assert.NotContains(t, got.err.Error(), "SECRETtoken")
			assert.Empty(t, got.stderr, "nothing is sent")
		})
	}
}

// TestSendCanceled verifies that a send whose context has ended reports the
// context's error rather than the services' errors.
func TestSendCanceled(t *testing.T) {
	t.Parallel()

	url, _ := newWebhook(t, http.StatusOK)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := run(ctx, strings.NewReader(""), &bytes.Buffer{}, &settings{
		message: "hi", title: "", urls: []string{url}, verbose: false,
	})
	require.ErrorIs(t, err, context.Canceled)
}

// TestSendServiceOutput verifies what reaches stderr. The logger service's
// notification and the services' warnings always appear. With --verbose, each
// service's progress and the send's details appear too, with the URLs masked.
//
//nolint:paralleltest // Gets replies without a body through http.DefaultTransport, which another test's server.Close can break.
func TestSendServiceOutput(t *testing.T) {
	quiet := execute(t, []string{"logger://", "hello"}, "")
	require.NoError(t, quiet.err)
	assert.Equal(t, "INFO hello service=logger\n", quiet.stderr)

	url, _ := newWebhook(t, http.StatusOK)
	secretURL := strings.Replace(url, "://", "://user:SECRETpw@", 1)

	verbose := execute(t, []string{"-v", "-u", secretURL, "-m", strings.Repeat("x", 150), "-t", "Status"}, "")
	require.NoError(t, verbose.err)
	assert.NotContains(t, verbose.stderr, "SECRETpw")
	assert.Contains(t, verbose.stderr, "URL: generic://REDACTED@127.0.0.1")
	assert.Contains(t, verbose.stderr, "Message: "+strings.Repeat("x", 90))
	assert.Contains(t, verbose.stderr, " [...]\n")
	assert.Contains(t, verbose.stderr, "Title: Status\n")
	assert.Contains(t, verbose.stderr, "DEBUG ")
	assert.Contains(t, verbose.stderr, "Sent to 1 service(s)\n")
}

// TestReport verifies the error text for failed sends, with and without a
// [types.TargetError]. Each service is named by the position its URL was given,
// which differs from its index after a repeated URL was left out.
func TestReport(t *testing.T) {
	t.Parallel()

	require.NoError(t, report([]error{nil, nil}, []int{1, 2}))

	err := report([]error{
		nil,
		&types.TargetError{Err: errDelivery, URL: "discord", Index: 1},
		errDelivery,
	}, []int{1, 3, 4})
	require.ErrorIs(t, err, options.ErrSend)
	assert.EqualError(t, err, "sending failed for 2 of 3 service(s)\n"+
		"  URL 3 (discord): delivery refused\n"+
		"  URL 4: delivery refused")
}

// TestRemoveDuplicates verifies that repeated strings are left out and the first
// order is kept. Each kept string has the position where it was first given.
func TestRemoveDuplicates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         []string
		want          []string
		wantPositions []int
	}{
		{
			name: "no duplicates", input: []string{"a", "b", "c"},
			want: []string{"a", "b", "c"}, wantPositions: []int{1, 2, 3},
		},
		{
			name: "duplicate inside", input: []string{"a", "b", "a", "c"},
			want: []string{"a", "b", "c"}, wantPositions: []int{1, 2, 4},
		},
		{
			name: "duplicate at the end", input: []string{"a", "b", "c", "a"},
			want: []string{"a", "b", "c"}, wantPositions: []int{1, 2, 3},
		},
		{
			name: "adjacent duplicates", input: []string{"a", "b", "b", "c"},
			want: []string{"a", "b", "c"}, wantPositions: []int{1, 2, 4},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, positions := removeDuplicates(tc.input)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantPositions, positions)
		})
	}
}

// TestMaskedURL verifies that secrets are masked and that a URL naming no service
// shows only the mask.
func TestMaskedURL(t *testing.T) {
	t.Parallel()

	masked := maskedURL("discord://SECRETtoken@123456789")
	assert.NotContains(t, masked, "SECRETtoken")
	assert.Contains(t, masked, "123456789")
	assert.Equal(t, "REDACTED", maskedURL("nope://x"))
}
