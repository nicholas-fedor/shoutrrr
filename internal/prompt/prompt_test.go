package prompt

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// queryTimeout bounds each query in these tests, so a query that loops fails the
// test instead of hanging until the test binary times out.
const queryTimeout = 5 * time.Second

// Errors the tests' readers and validators return.
var (
	// errReadFailed is the read error the failing reader returns.
	errReadFailed = errors.New("read failed")

	// errHasSpace is the error noSpaces returns for an answer with a space.
	errHasSpace = errors.New("spaces not allowed")

	// errEmpty is the error nonEmpty returns for an empty answer.
	errEmpty = errors.New("answer is empty")
)

// TestDialogQueryBool covers the yes and no answers QueryBool reads from the
// input and from props, and that it asks again after an answer that is neither.
func TestDialogQueryBool(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		props   map[string]string
		want    bool
		wantOut string
	}{
		{name: "yes", input: "yes\n", want: true},
		{name: "y", input: "y\n", want: true},
		{name: "true", input: "true\n", want: true},
		{name: "1", input: "1\n", want: true},
		{name: "no", input: "no\n", want: false},
		{name: "0", input: "0\n", want: false},
		{name: "neither, then yes", input: "maybe\nyes\n", want: true, wantOut: "answer must be yes or no"},
		{name: "prop yes", props: map[string]string{"key": "yes"}, want: true, wantOut: "Using prop value"},
		{name: "prop no", props: map[string]string{"key": "no"}, want: false, wantOut: "Using prop value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			dialog := NewDialog(strings.NewReader(tt.input), &out, tt.props)

			got, err := dialog.QueryBool("Continue?", "key")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Contains(t, out.String(), tt.wantOut)
		})
	}
}

// TestDialogQueryString covers answers from the input and from props, and that
// an invalid answer or prop is reported and asked again while input lasts.
func TestDialogQueryString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		props     map[string]string
		validator func(string) error
		want      string
		wantOut   string
	}{
		{name: "any answer", input: "hello there\n", validator: acceptAny, want: "hello there"},
		{name: "empty answer", input: "\n", validator: acceptAny, want: ""},
		{name: "valid answer", input: "user\n", validator: noSpaces, want: "user"},
		{name: "invalid, then valid", input: "a b\nab\n", validator: noSpaces, want: "ab", wantOut: "spaces not allowed\n\n"},
		{name: "prop value", props: map[string]string{"key": "prop"}, validator: acceptAny, want: "prop", wantOut: "Using prop value"},
		{
			name:      "invalid prop value, then typed answer",
			input:     "typed\n",
			props:     map[string]string{"key": "has space"},
			validator: noSpaces,
			want:      "typed",
			wantOut:   "is not valid for",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			dialog := NewDialog(strings.NewReader(tt.input), &out, tt.props)

			got, err := dialog.QueryString("Enter:", tt.validator, "key")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Contains(t, out.String(), tt.wantOut)
		})
	}
}

// TestQueryStringStopsWhenInputCloses verifies that a query returns
// ErrInputClosed once the input ends, and that a later query returns it
// without prompting.
func TestQueryStringStopsWhenInputCloses(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	dialog := NewDialog(strings.NewReader(""), &out, nil)

	answer, err := queryWithTimeout(t, dialog, "token")
	assert.Empty(t, answer)
	require.ErrorIs(t, err, ErrInputClosed)

	prompts := strings.Count(out.String(), "Enter:")

	answer, err = queryWithTimeout(t, dialog, "chat")
	assert.Empty(t, answer)
	require.ErrorIs(t, err, ErrInputClosed)
	assert.Equal(t, prompts, strings.Count(out.String(), "Enter:"), "a later query must not prompt")
}

// TestQueryStringUsesPropsAfterInputCloses verifies that a valid prop answers a
// query even after the input has ended.
func TestQueryStringUsesPropsAfterInputCloses(t *testing.T) {
	t.Parallel()

	dialog := NewDialog(strings.NewReader(""), io.Discard, map[string]string{"chat": "12345"})

	_, err := queryWithTimeout(t, dialog, "token")
	require.ErrorIs(t, err, ErrInputClosed)

	answer, err := queryWithTimeout(t, dialog, "chat")
	require.NoError(t, err)
	assert.Equal(t, "12345", answer)
}

// TestQueryStringStopsOnReadError verifies that a read error ends the query and
// is returned, instead of prompting again.
func TestQueryStringStopsOnReadError(t *testing.T) {
	t.Parallel()

	dialog := NewDialog(iotest.ErrReader(errReadFailed), io.Discard, nil)

	answer, err := queryWithTimeout(t, dialog, "token")
	assert.Empty(t, answer)
	require.ErrorIs(t, err, errReadFailed)
}

// TestQueryStringWritesOnlyThePrompt verifies that a question writes only its
// prompt, followed by a space.
func TestQueryStringWritesOnlyThePrompt(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	answer, err := NewDialog(strings.NewReader("typed\n"), &out, nil).QueryString("Enter:", acceptAny, "key")
	require.NoError(t, err)
	assert.Equal(t, "typed", answer)
	assert.Equal(t, "Enter: ", out.String())
}

// TestDialogWritelnf verifies that Writelnf formats its message and ends it
// with a line break.
func TestDialogWritelnf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		format string
		values []any
		want   string
	}{
		{name: "plain", format: "Hello", want: "Hello\n"},
		{name: "formatted", format: "Name: %s, Age: %d", values: []any{"Bob", 25}, want: "Name: Bob, Age: 25\n"},
		{name: "empty", format: "", want: "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			NewDialog(strings.NewReader(""), &out, nil).Writelnf(tt.format, tt.values...)

			assert.Equal(t, tt.want, out.String())
		})
	}
}

// TestNewDialogWithoutReaderOrWriter verifies that a dialog given neither a
// reader nor a writer writes where a dialog given os.Stdout writes. The
// comparison holds when a Windows console wraps os.Stdout.
func TestNewDialogWithoutReaderOrWriter(t *testing.T) {
	t.Parallel()

	assert.Equal(t, NewDialog(nil, os.Stdout, nil).writer, NewDialog(nil, nil, nil).writer)
}

// TestNewDialogFileWriter verifies that a dialog writes to a file it is given,
// which it may wrap for a Windows console, and accepts a nil file.
func TestNewDialogFileWriter(t *testing.T) {
	t.Parallel()

	file, err := os.CreateTemp(t.TempDir(), "dialog")
	require.NoError(t, err)

	NewDialog(strings.NewReader(""), file, nil).Writelnf("hello")
	require.NoError(t, file.Close())

	written, err := os.ReadFile(file.Name())
	require.NoError(t, err)
	assert.Equal(t, "hello\n", string(written))

	assert.NotPanics(t, func() { NewDialog(strings.NewReader(""), (*os.File)(nil), nil) })
}

// TestScanError verifies that a scanner stopped by a read error reports it,
// and one stopped by the end of input reports ErrInputClosed.
func TestScanError(t *testing.T) {
	t.Parallel()

	// tests lists the scanner input with the error ScanError should report.
	tests := []struct {
		input   io.Reader
		wantErr error
		name    string
	}{
		{name: "input ends", input: strings.NewReader("line\n"), wantErr: ErrInputClosed},
		{name: "read fails", input: iotest.ErrReader(errReadFailed), wantErr: errReadFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scanner := bufio.NewScanner(tt.input)
			for scanner.Scan() {
			}

			require.ErrorIs(t, ScanError(scanner), tt.wantErr)
		})
	}
}

// TestKnownProps verifies that props are keyed in lower case. A key the caller
// does not read is rejected with the keys listed. One key in two spellings is
// rejected with both named.
func TestKnownProps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		props   map[string]string
		want    map[string]string
		wantErr error
		name    string
		wantMsg string
	}{
		{name: "none", props: nil, want: map[string]string{}},
		{name: "any case", props: map[string]string{"token": "a", "APIURL": "b"}, want: map[string]string{"token": "a", "apiurl": "b"}},
		{
			name:    "unknown key",
			props:   map[string]string{"token": "a", "apiurll": "b"},
			wantErr: format.ErrInvalidConfigKey,
			wantMsg: `invalid property: not a valid config key: "apiurll" (available: apiurl, token)`,
		},
		{
			name:    "two spellings",
			props:   map[string]string{"token": "a", "Token": "b"},
			wantErr: format.ErrConflictingKeys,
			wantMsg: `invalid property: config setting given under more than one key: "Token" and "token"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := KnownProps(tt.props, "token", "apiurl")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorIs(t, err, types.ErrInvalidProp)
				require.EqualError(t, err, tt.wantMsg)
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// acceptAny is a validator that accepts every answer.
//
// Returns:
//   - error: always nil.
func acceptAny(string) error {
	return nil
}

// nonEmpty is a validator that fails an empty answer.
//
// Parameters:
//   - answer: the answer.
//
// Returns:
//   - error: errEmpty for an empty answer, else nil.
func nonEmpty(answer string) error {
	if answer == "" {
		return errEmpty
	}

	return nil
}

// noSpaces is a validator that fails an answer with a space.
//
// Parameters:
//   - answer: the answer.
//
// Returns:
//   - error: errHasSpace for an answer with a space, else nil.
func noSpaces(answer string) error {
	if strings.Contains(answer, " ") {
		return errHasSpace
	}

	return nil
}

// queryWithTimeout asks for a non-empty answer and fails the test when the query
// does not return within the query timeout.
//
// Parameters:
//   - t: the test.
//   - dialog: the dialog to query.
//   - key: the prop key for the answer.
//
// Returns:
//   - string: the answer.
//   - error: the error the query returned.
func queryWithTimeout(t *testing.T, dialog *Dialog, key string) (string, error) {
	t.Helper()

	// result holds what the query returned.
	type result struct {
		err    error
		answer string
	}

	done := make(chan result, 1)

	go func() {
		answer, err := dialog.QueryString("Enter:", nonEmpty, key)
		done <- result{err: err, answer: answer}
	}()

	select {
	case got := <-done:
		return got.answer, got.err
	case <-time.After(queryTimeout):
		t.Fatalf("query for %q did not return", key)

		return "", nil
	}
}

// TestKnownArgs verifies that args up to the count the caller reads pass, and
// that more are rejected with both counts.
func TestKnownArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		wantMsg string
		args    []string
		most    int
	}{
		{name: "none for none", most: 0},
		{name: "one for one", args: []string{"a"}, most: 1},
		{name: "one for none", args: []string{"a"}, most: 0, wantMsg: "invalid generator arguments: 1 given, none read"},
		{name: "two for one", args: []string{"a", "b"}, most: 1, wantMsg: "invalid generator arguments: 2 given, at most 1 read"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := KnownArgs(tt.args, tt.most)
			if tt.wantMsg == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, types.ErrInvalidArgs)
			require.EqualError(t, err, tt.wantMsg)
		})
	}
}
