package e2e_test

import (
	"bufio"
	"log"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/incident/watchgoose"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Environment variables that configure the tests.
const (
	// checkURLVar names the service URL of a check, such as
	// watchgoose://CHECK_UUID.
	checkURLVar = "SHOUTRRR_WATCHGOOSE_URL"
	// createURLVar names the optional service URL of a ping key and a slug
	// that the tests may create a check for, such as
	// watchgoose://PING_KEY/shoutrrr-e2e?create=yes.
	createURLVar = "SHOUTRRR_WATCHGOOSE_CREATE_URL"
)

// TestMain loads the .env file in this directory, if any, before running the
// tests.
func TestMain(m *testing.M) {
	loadEnvFile(".env")

	os.Exit(m.Run())
}

// newService returns a service for the URL an environment variable holds,
// skipping the test when the variable is unset.
//
// Parameters:
//   - t: the test.
//   - variable: the environment variable that holds the service URL.
//
// Returns:
//   - *watchgoose.Service: the service.
func newService(t *testing.T, variable string) *watchgoose.Service {
	t.Helper()

	envURL := os.Getenv(variable)
	if envURL == "" {
		t.Skipf("%s not set, skipping Watchgoose e2e test", variable)
	}

	serviceURL, err := url.Parse(envURL)
	require.NoError(t, err)

	service := &watchgoose.Service{}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "[Test] ", 0)))

	return service
}

// ping sends one ping with a state and an optional run ID.
//
// Parameters:
//   - t: the test.
//   - service: the service to send through.
//   - state: the ping's state.
//   - runID: the ping's run ID, or empty for none.
//   - message: the ping's log.
func ping(t *testing.T, service *watchgoose.Service, state, runID, message string) {
	t.Helper()

	params := types.Params{"state": state}
	if runID != "" {
		params["rid"] = runID
	}

	require.NoError(t, service.Send(message, &params))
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

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])

			value = strings.Trim(value, `"'`)
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, value)
			}
		}
	}
}
