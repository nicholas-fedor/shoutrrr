package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/fluxer"
)

// postedMessage is a message as the Fluxer API returns it.
type postedMessage struct {
	// Author is the account or webhook the message is shown under.
	Author struct {
		// Username is the name shown for the message.
		Username string `json:"username"`
	} `json:"author"`
	// Content is the message's text.
	Content string `json:"content"`
	// WebhookID is the ID of the webhook that posted the message, or empty.
	WebhookID string `json:"webhook_id"` //nolint:tagliatelle // Fluxer names the field.
	// Mentions holds the users the message notified.
	Mentions []jsontext.Value `json:"mentions"`
	// MentionEveryone is whether the message notified everyone.
	MentionEveryone bool `json:"mention_everyone"` //nolint:tagliatelle // Fluxer names the field.
}

// Settings for the requests the tests make to Fluxer directly.
const (
	// apiTimeout bounds each API request.
	apiTimeout = 10 * time.Second
	// availabilityTimeout bounds the API check that decides whether to skip.
	availabilityTimeout = 2 * time.Second
	// threadsFeature is the client capability a user session declares to use
	// the thread routes.
	threadsFeature = "channel_threads"
	// publicThread is the type of a public thread in a text channel.
	publicThread = 11
	// historyLimit is the number of recent messages a test reads back.
	historyLimit = "50"
)

// runID tells the messages of this run of the tests from those of earlier
// runs.
var runID = strconv.FormatInt(time.Now().UnixNano(), 36)

// TestMain loads the .env file in this directory, which setup.sh writes after
// it creates the webhook, before running the tests.
//
// Environment variables:
//   - SHOUTRRR_FLUXER_URL: the service URL of the webhook
//   - SHOUTRRR_FLUXER_API_URL: the base URL of the API with its version, such
//     as http://localhost:8080/api/v1
//   - SHOUTRRR_FLUXER_SESSION: a session token of an account that can read the
//     webhook's channel
//   - SHOUTRRR_FLUXER_CHANNEL_ID: the ID of the webhook's channel
func TestMain(m *testing.M) {
	loadEnvFile(".env")

	os.Exit(m.Run())
}

// requireFluxer skips the test when Fluxer is not configured or not
// reachable.
//
// It fails the test when the instance answers the API check with any status
// but 200, such as 401 for a session the instance does not know. A skip there
// would report a run that tested nothing as passed.
//
// Parameters:
//   - t: the test.
func requireFluxer(t *testing.T) {
	t.Helper()

	for _, name := range []string{
		"SHOUTRRR_FLUXER_URL", "SHOUTRRR_FLUXER_API_URL", "SHOUTRRR_FLUXER_SESSION", "SHOUTRRR_FLUXER_CHANNEL_ID",
	} {
		if os.Getenv(name) == "" {
			t.Skip("Fluxer is not configured, skipping e2e tests")
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), availabilityTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL("/users/@me"), http.NoBody)
	require.NoError(t, err)

	req.Header.Set("Authorization", os.Getenv("SHOUTRRR_FLUXER_SESSION"))

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("Fluxer is not available, skipping e2e tests: %v", err)
	}

	defer func() { _ = res.Body.Close() }()

	require.Equalf(t, http.StatusOK, res.StatusCode, "Fluxer answered the API check with %s", res.Status)
}

// apiURL returns the URL of an API path.
//
// Parameters:
//   - path: the path after the API's base URL, such as /users/@me.
//
// Returns:
//   - string: the URL.
func apiURL(path string) string {
	return strings.TrimSuffix(os.Getenv("SHOUTRRR_FLUXER_API_URL"), "/") + path
}

// apiRequest sends a request to the API with the account's session and
// returns its reply.
//
// Parameters:
//   - t: the test.
//   - method: the HTTP method.
//   - path: the path after the API's base URL.
//   - payload: the JSON body, or nil for none.
//   - wantStatus: the status the reply must have.
//
// Returns:
//   - []byte: the reply's body.
func apiRequest(t *testing.T, method, path string, payload any, wantStatus int) []byte {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), apiTimeout)
	defer cancel()

	var body io.Reader = http.NoBody

	if payload != nil {
		encoded, err := json.Marshal(payload)
		require.NoError(t, err)

		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, apiURL(path), body)
	require.NoError(t, err)

	req.Header.Set("Authorization", os.Getenv("SHOUTRRR_FLUXER_SESSION"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Fluxer-Features", threadsFeature)

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = res.Body.Close() }()

	reply, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, wantStatus, res.StatusCode, "%s %s answered %s", method, path, reply)

	return reply
}

// messagesWith returns the messages of a channel or thread whose content
// holds a marker, oldest first.
//
// Parameters:
//   - t: the test.
//   - channelID: the ID of the channel or thread.
//   - marker: text that only the test's messages hold.
//
// Returns:
//   - []postedMessage: the messages.
func messagesWith(t *testing.T, channelID, marker string) []postedMessage {
	t.Helper()

	reply := apiRequest(t, http.MethodGet, "/channels/"+channelID+"/messages?limit="+historyLimit, nil, http.StatusOK)

	var recent []postedMessage
	require.NoError(t, json.Unmarshal(reply, &recent))

	// The API returns the newest message first.
	slices.Reverse(recent)

	return slices.DeleteFunc(recent, func(posted postedMessage) bool {
		return !strings.Contains(posted.Content, marker)
	})
}

// startThread starts a public thread in the webhook's channel.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the thread's ID.
func startThread(t *testing.T) string {
	t.Helper()

	reply := apiRequest(t, http.MethodPost, "/channels/"+os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID")+"/threads",
		map[string]any{"name": t.Name(), "type": publicThread}, http.StatusCreated)

	var thread struct {
		// ID is the thread's ID.
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(reply, &thread))
	require.NotEmpty(t, thread.ID)

	return thread.ID
}

// serviceURL returns the service URL of the webhook with more query keys.
//
// Parameters:
//   - t: the test.
//   - query: keys to add to the service URL's query, such as "title=Backup",
//     or empty.
//
// Returns:
//   - string: the service URL.
func serviceURL(t *testing.T, query string) string {
	t.Helper()

	parsed, err := url.Parse(os.Getenv("SHOUTRRR_FLUXER_URL"))
	require.NoError(t, err)

	added, err := url.ParseQuery(query)
	require.NoError(t, err)

	values := parsed.Query()
	maps.Copy(values, added)

	parsed.RawQuery = values.Encode()

	return parsed.String()
}

// initializeService parses a service URL string, creates a fluxer.Service,
// and initializes it with a logger that writes to the test output.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//
// Returns:
//   - *fluxer.Service: the initialized service.
func initializeService(t *testing.T, rawURL string) *fluxer.Service {
	t.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	service := &fluxer.Service{}
	require.NoError(t, service.Initialize(parsed, log.New(t.Output(), "[Test] ", 0)))

	return service
}

// loadEnvFile sets the variables in a .env file that the environment does not
// already set.
//
// Parameters:
//   - filename: the .env file, which may be missing.
func loadEnvFile(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return
	}

	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
		if _, set := os.LookupEnv(key); !set {
			_ = os.Setenv(key, strings.TrimSpace(value))
		}
	}
}
