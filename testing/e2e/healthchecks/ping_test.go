package e2e_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/incident/healthchecks"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Values the tests ping with.
const (
	// runID is a run ID.
	runID = "123e4567-e89b-12d3-a456-426614174000"
	// unknownUUID is the UUID of no check.
	unknownUUID = "00000000-0000-4000-8000-000000000000"
	// bodyLimit is how many bytes of a ping's body the server keeps, which is
	// the default of a self-hosted server.
	bodyLimit = 10000
)

// TestPingStates verifies that each state reaches Healthchecks as the kind of
// ping it names, with the title and the message as the ping's log.
func TestPingStates(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	// tests lists sends with the kind of ping Healthchecks records for each.
	tests := []struct {
		name     string
		query    string
		wantType string
	}{
		{name: "success by default", wantType: "success"},
		{name: "start", query: "state=start", wantType: "start"},
		{name: "fail", query: "state=fail", wantType: "fail"},
		{name: "log", query: "state=log", wantType: "log"},
		{name: "exit status 0", query: "state=0", wantType: "success"},
		{name: "exit status 3", query: "state=3", wantType: "fail"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			created := createCheck(t, "")
			service := initializeService(t, serviceURLOf(t, created.PingURL, tt.query+"&title=Nightly+backup"))

			require.NoError(t, service.Send("12 GB copied", nil))

			pings := pingsOf(t, created.UUID)
			require.Len(t, pings, 1)
			assert.Equal(t, tt.wantType, pings[0].Type)
			assert.Equal(t, "POST", pings[0].Method)
			assert.True(t, strings.HasPrefix(pings[0].UserAgent, "shoutrrr/"), "user agent %q", pings[0].UserAgent)
			assert.Equal(t, "Nightly backup\n12 GB copied", logOf(t, created.UUID, &pings[0]))
		})
	}
}

// TestPingRunID verifies that a start ping and the ping that ends the run
// carry the run ID they were sent with.
func TestPingRunID(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	created := createCheck(t, "")
	service := initializeService(t, serviceURLOf(t, created.PingURL, ""))

	require.NoError(t, service.Send("starting", &types.Params{"state": "start", "rid": runID}))
	require.NoError(t, service.Send("done", &types.Params{"state": "0", "rid": runID}))

	pings := pingsOf(t, created.UUID)
	require.Len(t, pings, 2)
	assert.Equal(t, []string{"start", "success"}, []string{pings[0].Type, pings[1].Type})
	assert.Equal(t, []string{runID, runID}, []string{pings[0].RunID, pings[1].RunID})
}

// TestPingWithoutLog verifies that a send with neither a message nor a title
// is a ping without a stored body.
func TestPingWithoutLog(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	created := createCheck(t, "")

	require.NoError(t, initializeService(t, serviceURLOf(t, created.PingURL, "")).Send("", nil))

	pings := pingsOf(t, created.UUID)
	require.Len(t, pings, 1)
	assert.Empty(t, pings[0].BodyURL)
}

// TestPingUpperCaseUUID verifies that a check UUID written in upper case
// reaches its check, which the server finds only in lower case.
func TestPingUpperCaseUUID(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	created := createCheck(t, "")
	upper := strings.Replace(created.PingURL, created.UUID, strings.ToUpper(created.UUID), 1)

	require.NotEqual(t, created.PingURL, upper)
	require.NoError(t, initializeService(t, serviceURLOf(t, upper, "")).Send("Message", nil))
	assert.Len(t, pingsOf(t, created.UUID), 1)
}

// TestPingSlug verifies pings to a check named by the project's ping key and
// the check's slug. With create, the first ping to an unknown slug makes the
// check. The next one pings that same check.
func TestPingSlug(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	pingKey := os.Getenv("SHOUTRRR_HEALTHCHECKS_PING_KEY")
	if pingKey == "" {
		t.Skip("SHOUTRRR_HEALTHCHECKS_PING_KEY is not set")
	}

	t.Run("existing check", func(t *testing.T) {
		t.Parallel()

		slug := "shoutrrr-e2e-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		created := createCheck(t, slug)
		slugURL := strings.Replace(created.PingURL, created.UUID, pingKey+"/"+slug, 1)

		require.NoError(t, initializeService(t, serviceURLOf(t, slugURL, "state=start")).Send("Message", nil))

		pings := pingsOf(t, created.UUID)
		require.Len(t, pings, 1)
		assert.Equal(t, "start", pings[0].Type)
	})

	t.Run("check made by its first ping", func(t *testing.T) {
		t.Parallel()

		// Another check's ping URL gives the address of the ping endpoint.
		other := createCheck(t, "")
		slug := "shoutrrr-e2e-new-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		slugURL := strings.Replace(other.PingURL, other.UUID, pingKey+"/"+slug, 1)

		t.Cleanup(func() {
			for _, made := range checksWithSlug(t, slug) {
				deleteCheck(t, made.UUID)
			}
		})

		// Without create, the slug names no check.
		err := initializeService(t, serviceURLOf(t, slugURL, "")).Send("Message", nil)
		require.ErrorIs(t, err, healthchecks.ErrUnexpectedStatus)
		require.ErrorContains(t, err, "404 Not Found: not found")
		require.Empty(t, checksWithSlug(t, slug))

		service := initializeService(t, serviceURLOf(t, slugURL, "create=yes"))
		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Send("second", &types.Params{"state": "fail"}))

		made := checksWithSlug(t, slug)
		require.Len(t, made, 1)

		pings := pingsOf(t, made[0].UUID)
		require.Len(t, pings, 2)
		assert.Equal(t, []string{"success", "fail"}, []string{pings[0].Type, pings[1].Type})
	})
}

// TestPingRefused verifies that a ping the server refuses fails the send with
// the status and the reason the server gives.
func TestPingRefused(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	created := createCheck(t, "")

	// tests lists ping URLs with the end of the error a send to each returns.
	tests := []struct {
		name    string
		pingURL string
		wantErr string
	}{
		{
			name:    "unknown check UUID",
			pingURL: strings.Replace(created.PingURL, created.UUID, unknownUUID, 1),
			wantErr: "404 Not Found: not found",
		},
		{
			name:    "ping endpoint without its base path",
			pingURL: strings.Replace(created.PingURL, "/ping/", "/", 1),
			wantErr: "404 Not Found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := initializeService(t, serviceURLOf(t, tt.pingURL, "")).Send("Message", nil)

			require.ErrorIs(t, err, healthchecks.ErrUnexpectedStatus)
			require.EqualError(t, err, "server returned unexpected status: "+tt.wantErr)
		})
	}
}

// TestPingLongMessage verifies that a message longer than the server keeps is
// sent whole and accepted. The server stores its first 10000 bytes.
func TestPingLongMessage(t *testing.T) {
	t.Parallel()
	requireHealthchecks(t)

	created := createCheck(t, "")
	message := strings.Repeat("a", bodyLimit) + "the end"

	require.NoError(t, initializeService(t, serviceURLOf(t, created.PingURL, "")).Send(message, nil))

	pings := pingsOf(t, created.UUID)
	require.Len(t, pings, 1)
	assert.Equal(t, strings.Repeat("a", bodyLimit), logOf(t, created.UUID, &pings[0]))
}
