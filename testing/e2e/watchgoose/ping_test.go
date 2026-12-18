package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// runID pairs the start ping of the run test with the ping that ends the run.
const runID = "7d1c2a44-58c1-4f5e-9d36-0e2f7a1b9c35"

// TestWatchgooseRun verifies that Watchgoose accepts the pings of one run of
// a job. A start ping and an exit status of 0 share a run ID. A log ping
// follows. The check ends in the up state.
//
//nolint:paralleltest // Sends to a live service one ping at a time.
func TestWatchgooseRun(t *testing.T) {
	service := newService(t, checkURLVar)

	ping(t, service, "start", runID, "E2E Test: run started")
	ping(t, service, "0", runID, "E2E Test: run finished with exit status 0")
	ping(t, service, "log", "", "E2E Test: log line that leaves the status as it is")
}

// TestWatchgooseCreate verifies that a ping key URL with create pings a check
// that may not exist yet. Watchgoose creates the check on the first run of
// this test and pings it on later runs.
//
//nolint:paralleltest // Sends to a live service one ping at a time.
func TestWatchgooseCreate(t *testing.T) {
	service := newService(t, createURLVar)

	require.NoError(t, service.Send("E2E Test: ping that creates its check when missing", nil))
}
