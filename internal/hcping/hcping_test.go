package hcping

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// countingReader counts the bytes read through it.
type countingReader struct {
	// reader is the reader the bytes come from.
	reader io.Reader
	// count is the number of bytes read so far.
	count int
}

// Values shared by the tests.
const (
	// testUUID is a check UUID.
	testUUID = "5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278"
	// testRunID is a run ID.
	testRunID = "123e4567-e89b-12d3-a456-426614174000"
	// testPingKey is a ping key in the form the Healthchecks docs show.
	testPingKey = "fqOOd6-F4MMNuCEnzTU01w"
)

// errRead is the error of a reply body that cannot be read.
var errRead = errors.New("connection reset")

// Read reads from the wrapped reader and adds to the count.
//
// Parameters:
//   - buffer: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: the wrapped reader's error.
func (c *countingReader) Read(buffer []byte) (int, error) {
	read, err := c.reader.Read(buffer)
	c.count += read

	return read, err
}

// TestPingURL verifies the ping URL of each kind of ping, with the address of
// a ping endpoint and without one.
func TestPingURL(t *testing.T) {
	t.Parallel()

	// tests lists pings with the text each one adds.
	tests := []struct {
		name string
		want string
		ping Ping
	}{
		{name: "check UUID", ping: Ping{Key: testUUID}, want: testUUID},
		{name: "check UUID in upper case", ping: Ping{Key: strings.ToUpper(testUUID)}, want: testUUID},
		{
			name: "run ID",
			ping: Ping{Key: testUUID, State: "start", RunID: testRunID},
			want: testUUID + "/start?rid=" + testRunID,
		},
		{
			name: "run ID in upper case",
			ping: Ping{Key: testUUID, RunID: strings.ToUpper(testRunID)},
			want: testUUID + "?rid=" + strings.ToUpper(testRunID),
		},
		{
			name: "ping key and slug",
			ping: Ping{Key: testPingKey, Slug: "database-backup"},
			want: testPingKey + "/database-backup",
		},
		{name: "ping key and slug with a state", ping: Ping{Key: testPingKey, Slug: "db", State: "3"}, want: testPingKey + "/db/3"},
		{name: "slug in the form of a UUID", ping: Ping{Key: testPingKey, Slug: testUUID}, want: testPingKey + "/" + testUUID},
		{name: "create", ping: Ping{Key: testPingKey, Slug: "db", Create: true}, want: testPingKey + "/db?create=1"},
		{
			name: "create with a run ID",
			ping: Ping{Key: testPingKey, Slug: "db", State: "fail", Create: true, RunID: testRunID},
			want: testPingKey + "/db/fail?create=1&rid=" + testRunID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.ping.URL()

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			got, err = tt.ping.URL("https://", "ping.example", "/")

			require.NoError(t, err)
			assert.Equal(t, "https://ping.example/"+tt.want, got)
		})
	}
}

// TestPingURLErrors verifies the pings that are rejected, each with the error
// that names what is wrong.
func TestPingURLErrors(t *testing.T) {
	t.Parallel()

	// tests lists pings with the error each one gives.
	tests := []struct {
		wantErr error
		name    string
		ping    Ping
	}{
		{name: "no key", ping: Ping{}, wantErr: ErrKeyMissing},
		{name: "slug without a key", ping: Ping{Slug: "db"}, wantErr: ErrKeyMissing},
		{name: "run ID that is no UUID", ping: Ping{Key: testUUID, RunID: "run-7"}, wantErr: ErrInvalidRunID},
		{name: "ping key without a slug", ping: Ping{Key: testPingKey}, wantErr: ErrInvalidUUID},
		{name: "create with a check UUID", ping: Ping{Key: testUUID, Create: true}, wantErr: ErrCreateWithoutSlug},
		{name: "check UUID with a slug", ping: Ping{Key: testUUID, Slug: "fail"}, wantErr: ErrUnexpectedSlug},
		{name: "ping key with a dot", ping: Ping{Key: "a.b", Slug: "db"}, wantErr: ErrInvalidPingKey},
		{name: "ping key of two dots", ping: Ping{Key: "..", Slug: "db"}, wantErr: ErrInvalidPingKey},
		{name: "ping key with a slash", ping: Ping{Key: "a/b", Slug: "db"}, wantErr: ErrInvalidPingKey},
		{name: "slug in upper case", ping: Ping{Key: testPingKey, Slug: "DB"}, wantErr: ErrInvalidSlug},
		{name: "slug with a state", ping: Ping{Key: testPingKey, Slug: "db/fail"}, wantErr: ErrInvalidSlug},
		{name: "unknown state", ping: Ping{Key: testUUID, State: "done"}, wantErr: ErrInvalidState},
		{name: "unknown state after a slug", ping: Ping{Key: testPingKey, Slug: "db", State: "256"}, wantErr: ErrInvalidState},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.ping.URL("https://ping.example/")

			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, got)
		})
	}
}

// TestPingURLAllocations verifies that a ping URL is built in one buffer.
// Writing a check UUID in lower case and an exit status of three digits must
// take no buffer of their own.
func TestPingURLAllocations(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	// tests lists the pings to write.
	tests := []struct {
		name string
		ping Ping
	}{
		{name: "check UUID", ping: Ping{Key: testUUID}},
		{name: "check UUID in upper case", ping: Ping{Key: strings.ToUpper(testUUID)}},
		{name: "exit status and run ID", ping: Ping{Key: testUUID, State: "255", RunID: testRunID}},
		{name: "ping key and slug", ping: Ping{Key: testPingKey, Slug: "database-backup", State: "start", Create: true, RunID: testRunID}},
	}

	for _, tt := range tests {
		allocs := testing.AllocsPerRun(100, func() { _, _ = tt.ping.URL("https://", "ping.example", "/") })

		assert.InDelta(t, 1, allocs, 0, tt.name)
	}
}

// TestPingURLLong verifies a ping URL that is longer than the buffer most are
// built in.
func TestPingURLLong(t *testing.T) {
	t.Parallel()

	endpoint := "https://hc.example.com/" + strings.Repeat("base/", 60)
	ping := Ping{Key: testPingKey, Slug: "database-backup", State: "255", RunID: testRunID, Create: true}

	got, err := ping.URL(endpoint)

	require.NoError(t, err)
	assert.Greater(t, len(got), stackURLSize)
	assert.Equal(t, endpoint+testPingKey+"/database-backup/255?create=1&rid="+testRunID, got)
}

// TestPingStates verifies what each state adds after the check.
func TestPingStates(t *testing.T) {
	t.Parallel()

	// tests lists states with the suffix of each, or no suffix and false for a
	// state that is rejected.
	tests := []struct {
		state string
		want  string
		ok    bool
	}{
		{state: "", want: "", ok: true},
		{state: "success", want: "", ok: true},
		{state: "SUCCESS", want: "", ok: true},
		{state: "start", want: "/start", ok: true},
		{state: "Fail", want: "/fail", ok: true},
		{state: "log", want: "/log", ok: true},
		{state: "0", want: "/0", ok: true},
		{state: "255", want: "/255", ok: true},
		{state: "9", want: "/9", ok: true},
		{state: "99", want: "/99", ok: true},
		{state: "007", want: "/7", ok: true},
		{state: "256", ok: false},
		{state: "-1", ok: false},
		{state: "+1", ok: false},
		{state: "1.5", ok: false},
		{state: "0x1", ok: false},
		{state: " 1", ok: false},
		{state: "failed", ok: false},
		{state: "successful", ok: false},
		{state: "ſtart", ok: false},
		{state: "FAİL", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			t.Parallel()

			got, err := (&Ping{Key: testUUID, State: tt.state}).URL()

			if !tt.ok {
				require.ErrorIs(t, err, ErrInvalidState)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, testUUID+tt.want, got)
		})
	}
}

// TestIsUUIDEveryByte verifies isUUID with every byte value at every place of
// a UUID. Only a hexadecimal digit keeps a digit's place valid. Only a hyphen
// keeps a hyphen's place valid.
func TestIsUUIDEveryByte(t *testing.T) {
	t.Parallel()

	for place := range len(testUUID) {
		for value := range 256 {
			text := []byte(testUUID)
			text[place] = byte(value)

			isHyphenPlace := testUUID[place] == '-'
			isHex := strings.IndexByte("0123456789abcdefABCDEF", byte(value)) >= 0
			want := isHex && !isHyphenPlace || value == '-' && isHyphenPlace

			require.Equal(t, want, isUUID(string(text)), "byte %#x at place %d", value, place)
		}
	}
}

// TestIsPingKey verifies which texts count as a project's ping key.
func TestIsPingKey(t *testing.T) {
	t.Parallel()

	// tests lists texts with whether each is a ping key.
	tests := []struct {
		text string
		want bool
	}{
		{text: testPingKey, want: true},
		{text: "a_b-C0", want: true},
		{text: "", want: false},
		{text: "a.b", want: false},
		{text: "a~b", want: false},
		{text: "a b", want: false},
		{text: "a/b", want: false},
		{text: "a%2Fb", want: false},
		{text: "ké", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, isPingKey(tt.text))
		})
	}
}

// TestIsSlug verifies which texts count as a check's slug.
func TestIsSlug(t *testing.T) {
	t.Parallel()

	// tests lists texts with whether each is a slug.
	tests := []struct {
		text string
		want bool
	}{
		{text: "database-backup", want: true},
		{text: "db_1", want: true},
		{text: "0", want: true},
		{text: "", want: false},
		{text: "Database", want: false},
		{text: "data base", want: false},
		{text: "data.base", want: false},
		{text: "db/fail", want: false},
		{text: "dé", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, isSlug(tt.text))
		})
	}
}

// TestSplitPath verifies how the path of a ping URL reads as a base path and a
// check.
func TestSplitPath(t *testing.T) {
	t.Parallel()

	// tests lists paths with the base path, key, and slug each one holds.
	tests := []struct {
		name     string
		path     string
		wantBase string
		wantKey  string
		wantSlug string
	}{
		{name: "empty", path: ""},
		{name: "slash alone", path: "/"},
		{name: "check UUID", path: "/" + testUUID, wantKey: testUUID},
		{name: "check UUID in upper case", path: "/" + strings.ToUpper(testUUID), wantKey: strings.ToUpper(testUUID)},
		{name: "check UUID after a base path", path: "/ping/" + testUUID, wantBase: "ping", wantKey: testUUID},
		{name: "check UUID after a long base path", path: "/tools/hc/ping/" + testUUID + "/", wantBase: "tools/hc/ping", wantKey: testUUID},
		{name: "one segment that is no UUID", path: "/" + testPingKey, wantKey: testPingKey},
		{name: "one segment that ends with a UUID", path: "x" + testUUID, wantKey: "x" + testUUID},
		{name: "ping key and slug", path: "/" + testPingKey + "/db", wantKey: testPingKey, wantSlug: "db"},
		{name: "ping key and slug after a base path", path: "ping/" + testPingKey + "/db", wantBase: "ping", wantKey: testPingKey, wantSlug: "db"},
		{name: "slug that ends with a UUID", path: "/" + testPingKey + "/x" + testUUID, wantKey: testPingKey, wantSlug: "x" + testUUID},
		{name: "state after a check UUID", path: "/" + testUUID + "/start", wantKey: testUUID, wantSlug: "start"},
		{name: "check UUID after a check UUID", path: "/" + testRunID + "/" + testUUID, wantBase: testRunID, wantKey: testUUID},
		{name: "empty segment before the slug", path: "/ping//db", wantBase: "ping", wantSlug: "db"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base, key, slug := SplitPath(tt.path)

			assert.Equal(t, tt.wantBase, base, "base path")
			assert.Equal(t, tt.wantKey, key, "key")
			assert.Equal(t, tt.wantSlug, slug, "slug")
		})
	}
}

// TestCheckStatus verifies how the status of a reply reads. A success status
// is no error. Its body stays unread. Any other status fails, quoting the
// reply when it gives a reason. A reply of a type that gives none stays unread.
func TestCheckStatus(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each one gives, or none.
	tests := []struct {
		name        string
		contentType string
		body        string
		wantErr     string
		statusCode  int
		wantUnread  bool
	}{
		{name: "ok", statusCode: http.StatusOK, contentType: "text/plain", body: "OK", wantUnread: true},
		{name: "created", statusCode: http.StatusCreated, contentType: "text/plain", body: "Created", wantUnread: true},
		{name: "no content", statusCode: http.StatusNoContent, wantUnread: true},
		{
			name:       "not found",
			statusCode: http.StatusNotFound, contentType: "text/plain; charset=utf-8", body: "not found",
			wantErr: "server returned unexpected status: 404 Not Found: not found",
		},
		{
			name:       "error page",
			statusCode: http.StatusNotFound, contentType: "text/html; charset=utf-8", body: "<!DOCTYPE html><html>",
			wantErr: "server returned unexpected status: 404 Not Found",
		},
		{
			name:       "JSON",
			statusCode: http.StatusBadGateway, contentType: "application/json", body: `{"error":"bad gateway"}`,
			wantErr: "server returned unexpected status: 502 Bad Gateway", wantUnread: true,
		},
		{
			name:       "text that holds the key",
			statusCode: http.StatusNotFound, contentType: "text/plain", body: "no route for /ping/" + testUUID,
			wantErr: "server returned unexpected status: 404 Not Found",
		},
		{
			name:       "informational status",
			statusCode: http.StatusSwitchingProtocols, contentType: "text/plain", body: "OK",
			wantErr: "server returned unexpected status: 101 Switching Protocols: OK",
		},
		{
			name:       "redirect",
			statusCode: http.StatusMultipleChoices, contentType: "text/plain", body: "OK",
			wantErr: "server returned unexpected status: 300 Multiple Choices: OK",
		},
	}

	// The error of a reply that breaks off names the status and the read error. It
	// leaves out the part that was read.
	t.Run("unreadable reply", func(t *testing.T) {
		t.Parallel()

		err := CheckStatus(&http.Response{
			Status:     "404 Not Found",
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       io.NopCloser(io.MultiReader(strings.NewReader("not"), iotest.ErrReader(errRead))),
		}, testUUID)

		require.ErrorIs(t, err, ErrUnexpectedStatus)
		require.ErrorIs(t, err, errRead)
		assert.EqualError(t, err, "server returned unexpected status: 404 Not Found: reading reply: "+errRead.Error())
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			body := &countingReader{reader: strings.NewReader(tt.body), count: 0}

			err := CheckStatus(&http.Response{
				Status:     strconv.Itoa(tt.statusCode) + " " + http.StatusText(tt.statusCode),
				StatusCode: tt.statusCode,
				Header:     http.Header{"Content-Type": {tt.contentType}},
				Body:       io.NopCloser(body),
			}, testUUID)

			assert.Equal(t, tt.wantUnread, body.count == 0)

			if tt.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

// TestLevelState verifies which message levels give a ping a state.
func TestLevelState(t *testing.T) {
	t.Parallel()

	// tests lists send params with the state their level gives, or none.
	tests := []struct {
		params *types.Params
		name   string
		want   string
		wantOK bool
	}{
		{name: "no params", params: nil},
		{name: "no level", params: &types.Params{"title": "T"}},
		{name: "debug", params: &types.Params{"level": "debug"}},
		{name: "info", params: &types.Params{"level": "info"}},
		{name: "warning", params: &types.Params{"level": "warning"}},
		{name: "error", params: &types.Params{"level": "error"}, want: "fail", wantOK: true},
		{name: "error in upper case", params: &types.Params{"level": "ERROR"}, want: "fail", wantOK: true},
		{name: "unknown level", params: &types.Params{"level": "fatal"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := LevelState(tt.params)

			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestNewRequest verifies the request of a ping. It is a POST of the log as
// plain text, which can be sent again. A ping without a log has no body.
func TestNewRequest(t *testing.T) {
	t.Parallel()

	// tests lists the logs to build a request for.
	tests := []struct {
		name string
		log  string
	}{
		{name: "log", log: "Nightly backup\n12 GB copied"},
		{name: "no log", log: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := NewRequest(t.Context(), "https://ping.example/"+testUUID+"/start", tt.log)

			require.NoError(t, err)
			assert.Equal(t, http.MethodPost, req.Method)
			assert.Equal(t, "https://ping.example/"+testUUID+"/start", req.URL.String())
			assert.Equal(t, http.Header{
				"Content-Type": {"text/plain; charset=utf-8"},
				"User-Agent":   {meta.UserAgent()},
			}, req.Header)

			// An added value must not reach the other header's value.
			req.Header.Add("Content-Type", "extra")
			assert.Equal(t, []string{meta.UserAgent()}, req.Header["User-Agent"])
			assert.Equal(t, int64(len(tt.log)), req.ContentLength)
			assert.Same(t, t.Context(), req.Context())

			if tt.log == "" {
				assert.Equal(t, http.NoBody, req.Body)

				return
			}

			for range 2 {
				body, err := req.GetBody()
				require.NoError(t, err)

				sent, err := io.ReadAll(body)
				require.NoError(t, err)
				assert.Equal(t, tt.log, string(sent))
			}
		})
	}
}

// TestNewRequestError verifies that a ping URL no request can hold gives an
// error without the URL, which holds the check's secret.
func TestNewRequestError(t *testing.T) {
	t.Parallel()

	req, err := NewRequest(t.Context(), "https://ping.example/"+testPingKey+"/%zz", "")

	require.Error(t, err)
	assert.Nil(t, req)
	assert.NotContains(t, err.Error(), testPingKey)
}

// TestReadReply verifies the text read from a reply. It is the whole reply
// without the whitespace around it. A longer reply gives none and is read one
// byte past the limit.
func TestReadReply(t *testing.T) {
	t.Parallel()

	// tests lists bodies with the text each one gives and the bytes read of it.
	tests := []struct {
		name     string
		body     string
		want     string
		wantRead int
	}{
		{name: "words", body: "not found", want: "not found", wantRead: 9},
		{name: "whitespace around the words", body: " ambiguous slug\r\n", want: "ambiguous slug", wantRead: 17},
		{name: "empty", body: "", want: "", wantRead: 0},
		{name: "only whitespace", body: " \n", want: "", wantRead: 2},
		{name: "at the length limit", body: strings.Repeat("a", maxReplyLength), want: strings.Repeat("a", maxReplyLength), wantRead: maxReplyLength},
		{name: "past the length limit", body: strings.Repeat("a", 4096), want: "", wantRead: maxReplyLength + 1},
		{name: "whitespace past the length limit", body: strings.Repeat("a", maxReplyLength) + "\n", want: "", wantRead: maxReplyLength + 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// readers lists ways a body can hand over the same bytes. Each
			// must read the same.
			readers := map[string]io.Reader{
				"whole":              strings.NewReader(tt.body),
				"one byte at a time": iotest.OneByteReader(strings.NewReader(tt.body)),
				"end with the data":  iotest.DataErrReader(strings.NewReader(tt.body)),
			}

			for name, reader := range readers {
				body := &countingReader{reader: reader, count: 0}

				got, err := ReadReply(body)

				require.NoError(t, err, name)
				assert.Equal(t, tt.want, string(got), name)
				assert.Equal(t, tt.wantRead, body.count, name)
			}
		})
	}
}

// TestReadReplyReadError verifies that a reply that cannot be read to its end
// gives the read error and no text, since the text read so far may be part of
// another.
func TestReadReplyReadError(t *testing.T) {
	t.Parallel()

	// tests lists bodies that fail with the error each read gives.
	tests := []struct {
		name    string
		body    io.Reader
		wantErr error
	}{
		{name: "before any text", body: iotest.ErrReader(errRead), wantErr: errRead},
		{name: "after some text", body: io.MultiReader(strings.NewReader("OK"), iotest.ErrReader(errRead)), wantErr: errRead},
		{
			// net/http reports a body that ends before its declared length so.
			name:    "cut off inside the text",
			body:    io.MultiReader(strings.NewReader("OK (not fou"), iotest.ErrReader(io.ErrUnexpectedEOF)),
			wantErr: io.ErrUnexpectedEOF,
		},
		{name: "context ended", body: iotest.ErrReader(context.DeadlineExceeded), wantErr: context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ReadReply(tt.body)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, got)
		})
	}
}

// TestReason verifies which text of a reply an error may quote.
func TestReason(t *testing.T) {
	t.Parallel()

	// tests lists replies with the reason each one gives.
	tests := []struct {
		name        string
		contentType string
		reply       string
		want        string
	}{
		{name: "plain text", contentType: "text/plain; charset=utf-8", reply: "not found", want: "not found"},
		{name: "plain text without a charset", contentType: "text/plain", reply: "invalid url format", want: "invalid url format"},
		{name: "plain text in upper case", contentType: "TEXT/PLAIN", reply: "ambiguous slug", want: "ambiguous slug"},
		{name: "another charset", contentType: "text/plain; charset=iso-8859-1", reply: "OK", want: "OK"},
		{name: "non-ASCII text", contentType: "text/plain", reply: "nicht gefunden: prüfen", want: "nicht gefunden: prüfen"},
		{name: "empty", contentType: "text/plain", reply: "", want: ""},
		{name: "several lines", contentType: "text/plain", reply: "invalid\nurl format", want: ""},
		{name: "invalid UTF-8", contentType: "text/plain", reply: "invalid \xff", want: ""},
		{name: "no content type", contentType: "", reply: "forbidden", want: ""},
		{name: "text sent as HTML", contentType: "text/html; charset=utf-8", reply: "not found", want: "not found"},
		{name: "text sent as HTML in another charset", contentType: "Text/HTML; charset=iso-8859-1", reply: "ambiguous slug", want: "ambiguous slug"},
		{name: "HTML with a tag", contentType: "text/html", reply: "<h1>Not Found</h1>", want: ""},
		{name: "HTML with the end of a tag", contentType: "text/html", reply: "not found>", want: ""},
		{name: "plain text with angle brackets", contentType: "text/plain; charset=utf-8", reply: "limit <5 a minute>", want: "limit <5 a minute>"},
		{name: "JSON", contentType: "application/json", reply: `{"error":"not found"}`, want: ""},
		{name: "malformed content type", contentType: "text/plain; charset", reply: "not found", want: ""},
		{name: "tab in the text", contentType: "text/plain", reply: "not\tfound", want: ""},
		{name: "the key", contentType: "text/plain", reply: "Sign in to open /ping/" + testPingKey + "/db", want: ""},
		{name: "the key in another case", contentType: "text/plain", reply: "Sign in to open /ping/" + strings.ToUpper(testPingKey), want: ""},
		{name: "the key in an escaped URL", contentType: "text/html", reply: "/login?next=%2Fping%2F" + testPingKey + "%2Fdb", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Reason(http.Header{"Content-Type": {tt.contentType}}, []byte(tt.reply), testPingKey))
		})
	}
}
