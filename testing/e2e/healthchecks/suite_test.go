package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/incident/healthchecks"
)

// check is a check as the Healthchecks Management API returns it.
type check struct {
	// UUID is the check's UUID.
	UUID string `json:"uuid"`
	// PingURL is the URL a job pings the check at.
	PingURL string `json:"ping_url"` //nolint:tagliatelle // The Management API names the field.
	// Slug is the check's slug.
	Slug string `json:"slug"`
}

// recordedPing is a ping as the Healthchecks Management API returns it.
type recordedPing struct {
	// Type is the kind of ping: success, start, fail, or log.
	Type string `json:"type"`
	// Method is the HTTP method of the ping request.
	Method string `json:"method"`
	// UserAgent is the User-Agent header of the ping request.
	UserAgent string `json:"ua"`
	// RunID is the ping's run ID, or empty for none.
	RunID string `json:"rid"`
	// BodyURL is where the ping's stored body can be read. It is empty for a
	// ping without a body.
	BodyURL string `json:"body_url"` //nolint:tagliatelle // The Management API names the field.
	// Number is the ping's number, counted from 1 for each check.
	Number int `json:"n"`
}

// Timeouts for the requests the tests make to Healthchecks directly.
const (
	// apiTimeout bounds each Management API request.
	apiTimeout = 10 * time.Second
	// availabilityTimeout bounds the API check that decides whether to skip.
	availabilityTimeout = 2 * time.Second
)

// TestMain loads the .env file in this directory, which setup.sh writes after
// it creates the project, before running the tests.
//
// Environment variables:
//   - SHOUTRRR_HEALTHCHECKS_API_URL: the base URL of the Management API, such
//     as http://localhost:8000/api/v3
//   - SHOUTRRR_HEALTHCHECKS_API_KEY: the project's read-write API key
//   - SHOUTRRR_HEALTHCHECKS_PING_KEY: the project's ping key
func TestMain(m *testing.M) {
	loadEnvFile(".env")

	os.Exit(m.Run())
}

// requireHealthchecks skips the test when Healthchecks is not configured or
// not reachable.
//
// It fails the test when the server answers the API check with any status but
// 200, such as 401 for an API key the server does not know. A skip there would
// report a run that tested nothing as passed.
//
// Parameters:
//   - t: the test.
func requireHealthchecks(t *testing.T) {
	t.Helper()

	if os.Getenv("SHOUTRRR_HEALTHCHECKS_API_URL") == "" || os.Getenv("SHOUTRRR_HEALTHCHECKS_API_KEY") == "" {
		t.Skip("Healthchecks is not configured, skipping e2e tests")
	}

	ctx, cancel := context.WithTimeout(t.Context(), availabilityTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL("/checks/"), http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Api-Key", os.Getenv("SHOUTRRR_HEALTHCHECKS_API_KEY"))

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("Healthchecks is not available, skipping e2e tests: %v", err)
	}

	defer func() { _ = res.Body.Close() }()

	require.Equalf(t, http.StatusOK, res.StatusCode, "Healthchecks answered the API check with %s", res.Status)
}

// apiURL returns the URL of a Management API path.
//
// Parameters:
//   - path: the path after the API's base URL, such as /checks/.
//
// Returns:
//   - string: the URL.
func apiURL(path string) string {
	return strings.TrimSuffix(os.Getenv("SHOUTRRR_HEALTHCHECKS_API_URL"), "/") + path
}

// apiRequest sends a request to the Management API and returns its reply.
//
// Parameters:
//   - t: the test.
//   - method: the HTTP method.
//   - target: the full URL of the request.
//   - payload: the JSON body, or nil for none.
//   - wantStatus: the status the reply must have.
//
// Returns:
//   - []byte: the reply's body.
func apiRequest(t *testing.T, method, target string, payload any, wantStatus int) []byte {
	t.Helper()

	// A cleanup runs after the test's context ends. Requests carry their own
	// context for that reason.
	ctx, cancel := context.WithTimeout(context.Background(), apiTimeout)
	defer cancel()

	var body io.Reader = http.NoBody

	if payload != nil {
		encoded, err := json.Marshal(payload)
		require.NoError(t, err)

		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, body)
	require.NoError(t, err)

	req.Header.Set("X-Api-Key", os.Getenv("SHOUTRRR_HEALTHCHECKS_API_KEY"))
	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = res.Body.Close() }()

	reply, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, wantStatus, res.StatusCode, "%s %s answered %s", method, target, reply)

	return reply
}

// createCheck creates a check through the Management API and deletes it when
// the test ends.
//
// Parameters:
//   - t: the test.
//   - slug: the check's slug, or an empty string for none.
//
// Returns:
//   - check: the new check.
func createCheck(t *testing.T, slug string) check {
	t.Helper()

	reply := apiRequest(t, http.MethodPost, apiURL("/checks/"), map[string]string{"name": t.Name(), "slug": slug}, http.StatusCreated)

	var created check
	require.NoError(t, json.Unmarshal(reply, &created))
	require.NotEmpty(t, created.UUID)

	t.Cleanup(func() { deleteCheck(t, created.UUID) })

	return created
}

// deleteCheck deletes a check through the Management API.
//
// Parameters:
//   - t: the test.
//   - uuid: the check's UUID.
func deleteCheck(t *testing.T, uuid string) {
	t.Helper()

	apiRequest(t, http.MethodDelete, apiURL("/checks/"+uuid), nil, http.StatusOK)
}

// checksWithSlug returns the project's checks that have a slug.
//
// Parameters:
//   - t: the test.
//   - slug: the slug.
//
// Returns:
//   - []check: the checks.
func checksWithSlug(t *testing.T, slug string) []check {
	t.Helper()

	reply := apiRequest(t, http.MethodGet, apiURL("/checks/?slug="+url.QueryEscape(slug)), nil, http.StatusOK)

	var listed struct {
		// Checks holds the checks the API returned.
		Checks []check `json:"checks"`
	}
	require.NoError(t, json.Unmarshal(reply, &listed))

	return listed.Checks
}

// pingsOf returns the pings Healthchecks recorded for a check, oldest first.
//
// Parameters:
//   - t: the test.
//   - uuid: the check's UUID.
//
// Returns:
//   - []recordedPing: the pings.
func pingsOf(t *testing.T, uuid string) []recordedPing {
	t.Helper()

	reply := apiRequest(t, http.MethodGet, apiURL("/checks/"+uuid+"/pings/"), nil, http.StatusOK)

	var listed struct {
		// Pings holds the pings the API returned, newest first.
		Pings []recordedPing `json:"pings"`
	}
	require.NoError(t, json.Unmarshal(reply, &listed))

	slices.Reverse(listed.Pings)

	return listed.Pings
}

// logOf returns the body Healthchecks stored for a ping.
//
// Parameters:
//   - t: the test.
//   - uuid: the check's UUID.
//   - recorded: the ping.
//
// Returns:
//   - string: the stored body, or an empty string for a ping without one.
func logOf(t *testing.T, uuid string, recorded *recordedPing) string {
	t.Helper()

	if recorded.BodyURL == "" {
		return ""
	}

	target := apiURL("/checks/" + uuid + "/pings/" + strconv.Itoa(recorded.Number) + "/body")

	return string(apiRequest(t, http.MethodGet, target, nil, http.StatusOK))
}

// serviceURLOf turns a ping URL into a service URL, as the docs tell a user to
// do. It replaces the scheme with the service's. A ping URL over HTTP gets
// disabletls=yes.
//
// Parameters:
//   - t: the test.
//   - pingURL: the check's ping URL.
//   - query: the query of the service URL, such as "state=start", or empty.
//
// Returns:
//   - string: the service URL.
func serviceURLOf(t *testing.T, pingURL, query string) string {
	t.Helper()

	parsed, err := url.Parse(pingURL)
	require.NoError(t, err)

	values, err := url.ParseQuery(query)
	require.NoError(t, err)

	if parsed.Scheme == "http" {
		values.Set("disabletls", "yes")
	}

	parsed.Scheme = healthchecks.Scheme
	parsed.RawQuery = values.Encode()

	return parsed.String()
}

// initializeService parses a service URL string, creates a
// healthchecks.Service, and initializes it with a logger that writes to the
// test output.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//
// Returns:
//   - *healthchecks.Service: the initialized service.
func initializeService(t *testing.T, rawURL string) *healthchecks.Service {
	t.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	service := &healthchecks.Service{}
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
