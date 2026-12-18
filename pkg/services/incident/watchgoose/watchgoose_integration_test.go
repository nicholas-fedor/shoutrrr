package watchgoose_test

import (
	"cmp"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/incident/watchgoose"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ping is one ping the fake Watchgoose recorded.
type ping struct {
	// check is the check's UUID, or its ping key and slug joined by a slash.
	check string
	// state is the ping's state: success, start, fail, log, or an exit status.
	state string
	// runID is the ping's run ID, or empty for none.
	runID string
	// log is the part of the request body that Watchgoose keeps.
	log string
}

// fakeWatchgoose is an in-process Watchgoose that answers pings as the
// Pinging API documents. Each test owns its fake and sends one ping at a time.
type fakeWatchgoose struct {
	// checks counts the checks behind each UUID, or each ping key and slug
	// joined by a slash. Two checks can share a slug.
	checks map[string]int
	// pings holds the pings that reached a check, in order.
	pings []ping
	// received counts the bytes of every request body.
	received int
	// atLimit makes the account refuse to create another check.
	atLimit bool
}

// roundTripFunc adapts a function to an [http.RoundTripper].
type roundTripFunc func(req *http.Request) (*http.Response, error)

// Values shared by the integration tests.
const (
	// checkUUID is the UUID of a check the fake Watchgoose knows.
	checkUUID = "5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278"
	// pingKey is the ping key of the project the fake Watchgoose knows.
	pingKey = "fqOOd6-F4MMNuCEnzTU01w"
	// runID is a run ID.
	runID = "123e4567-e89b-12d3-a456-426614174000"
	// bodyLimit is how many bytes of a ping's body Watchgoose keeps.
	bodyLimit = 10000
)

// Patterns of the paths the Pinging API routes, each with an optional state.
var (
	// uuidPath matches a ping by check UUID, which is routed only in lower
	// case.
	uuidPath = regexp.MustCompile(`^/ping/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:/(start|fail|log|[0-9]{1,3}))?$`)
	// slugPath matches a ping by ping key and slug.
	slugPath = regexp.MustCompile(`^/ping/([-_A-Za-z0-9]+)/([-_a-z0-9]+)(?:/(start|fail|log|[0-9]{1,3}))?$`)
)

// RoundTrip calls f with the request.
//
// Parameters:
//   - req: the request to send.
//
// Returns:
//   - *http.Response: the response from f.
//   - error: the error from f.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// ServeHTTP answers one ping.
//
// Parameters:
//   - w: the writer for the reply.
//   - r: the ping request.
func (f *fakeWatchgoose) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	f.received += len(body)

	var (
		check, state string
		bySlug       bool
	)

	if match := uuidPath.FindStringSubmatch(r.URL.Path); match != nil {
		check, state = match[1], match[2]
	} else if match := slugPath.FindStringSubmatch(r.URL.Path); match != nil {
		check, state, bySlug = match[1]+"/"+match[2], match[3], true
	}

	if check == "" || r.Host != "watchgoose.com" || r.Method != http.MethodPost {
		// A request that no route matches gets the site's error page.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "<!DOCTYPE html>")

		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	status := http.StatusOK

	switch count := f.checks[check]; {
	case count > 1:
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, "ambiguous slug")

		return
	case count == 1:
	case bySlug && r.URL.Query().Get("create") == "1":
		if f.atLimit {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "check limit reached")

			return
		}

		f.checks[check] = 1
		status = http.StatusCreated
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "not found")

		return
	}

	f.pings = append(f.pings, ping{
		check: check,
		state: cmp.Or(state, "success"),
		runID: r.URL.Query().Get("rid"),
		log:   string(body[:min(len(body), bodyLimit)]),
	})

	w.WriteHeader(status)
	_, _ = io.WriteString(w, http.StatusText(status))
}

// newFakeWatchgoose returns a fake Watchgoose with one check known by UUID.
//
// Returns:
//   - *fakeWatchgoose: the fake.
func newFakeWatchgoose() *fakeWatchgoose {
	return &fakeWatchgoose{
		checks:   map[string]int{checkUUID: 1},
		pings:    nil,
		received: 0,
		atLimit:  false,
	}
}

// newTestService returns a service initialized from rawURL whose requests
// reach a fake Watchgoose.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Watchgoose.
//   - rawURL: the service URL.
//
// Returns:
//   - *watchgoose.Service: the service.
func newTestService(t *testing.T, fake *fakeWatchgoose, rawURL string) *watchgoose.Service {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	service := &watchgoose.Service{}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))
	service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		fake.ServeHTTP(recorder, req)

		return recorder.Result(), nil
	})})

	return service
}

// TestIntegrationJobRun verifies that one service URL reports a whole run of a
// job. The start ping and the result share a run ID. The result is the job's
// exit status.
func TestIntegrationJobRun(t *testing.T) {
	t.Parallel()

	fake := newFakeWatchgoose()
	service := newTestService(t, fake, "watchgoose://"+checkUUID+"?title=Nightly+backup")

	require.NoError(t, service.Send("starting", &types.Params{"state": "start", "rid": runID}))
	require.NoError(t, service.Send("12 GB copied", &types.Params{"state": "0", "rid": runID}))
	require.NoError(t, service.Send("repository locked", &types.Params{"state": "3"}))

	assert.Equal(t, []ping{
		{check: checkUUID, state: "start", runID: runID, log: "Nightly backup\nstarting"},
		{check: checkUUID, state: "0", runID: runID, log: "Nightly backup\n12 GB copied"},
		{check: checkUUID, state: "3", runID: "", log: "Nightly backup\nrepository locked"},
	}, fake.pings)
}

// TestIntegrationUpperCaseUUID verifies that a check UUID written in upper
// case reaches its check, which Watchgoose finds only in lower case.
func TestIntegrationUpperCaseUUID(t *testing.T) {
	t.Parallel()

	fake := newFakeWatchgoose()
	service := newTestService(t, fake, "watchgoose://"+strings.ToUpper(checkUUID))

	require.NoError(t, service.Send("Message", nil))
	require.Len(t, fake.pings, 1)
	assert.Equal(t, checkUUID, fake.pings[0].check)
}

// TestIntegrationSlugCreatesCheck verifies that a ping key URL with create
// makes its check on the first ping and pings the same check afterwards.
func TestIntegrationSlugCreatesCheck(t *testing.T) {
	t.Parallel()

	fake := newFakeWatchgoose()
	service := newTestService(t, fake, "watchgoose://"+pingKey+"/database-backup?create=yes")

	require.NoError(t, service.Send("first", nil))
	require.NoError(t, service.Send("second", &types.Params{"state": "fail"}))

	assert.Equal(t, 1, fake.checks[pingKey+"/database-backup"])
	assert.Equal(t, []ping{
		{check: pingKey + "/database-backup", state: "success", runID: "", log: "first"},
		{check: pingKey + "/database-backup", state: "fail", runID: "", log: "second"},
	}, fake.pings)
}

// TestIntegrationRefusedPings verifies that a ping Watchgoose refuses fails
// the send with the status and Watchgoose's reason.
func TestIntegrationRefusedPings(t *testing.T) {
	t.Parallel()

	// tests lists sends with the end of the error each one returns.
	tests := []struct {
		setUp   func(fake *fakeWatchgoose)
		name    string
		rawURL  string
		wantErr string
	}{
		{
			name:    "unknown check UUID",
			rawURL:  "watchgoose://00000000-0000-4000-8000-000000000000",
			wantErr: "404 Not Found: not found",
		},
		{
			name:    "unknown slug without create",
			rawURL:  "watchgoose://" + pingKey + "/database-backup",
			wantErr: "404 Not Found: not found",
		},
		{
			name:    "slug that two checks share",
			rawURL:  "watchgoose://" + pingKey + "/database-backup",
			setUp:   func(fake *fakeWatchgoose) { fake.checks[pingKey+"/database-backup"] = 2 },
			wantErr: "409 Conflict: ambiguous slug",
		},
		{
			name:    "create at the account's check limit",
			rawURL:  "watchgoose://" + pingKey + "/database-backup?create=yes",
			setUp:   func(fake *fakeWatchgoose) { fake.atLimit = true },
			wantErr: "403 Forbidden: check limit reached",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeWatchgoose()
			if tt.setUp != nil {
				tt.setUp(fake)
			}

			err := newTestService(t, fake, tt.rawURL).Send("Message", nil)

			require.ErrorIs(t, err, watchgoose.ErrUnexpectedStatus)
			require.EqualError(t, err, "watchgoose returned unexpected status: "+tt.wantErr)
			assert.Empty(t, fake.pings)
		})
	}
}

// TestIntegrationLongMessage verifies that a message longer than Watchgoose
// keeps is sent whole. Watchgoose keeps its first 10000 bytes.
func TestIntegrationLongMessage(t *testing.T) {
	t.Parallel()

	fake := newFakeWatchgoose()
	service := newTestService(t, fake, "watchgoose://"+checkUUID)
	message := strings.Repeat("a", bodyLimit) + "the end"

	require.NoError(t, service.Send(message, nil))
	require.Len(t, fake.pings, 1)
	assert.Equal(t, len(message), fake.received)
	assert.Equal(t, strings.Repeat("a", bodyLimit), fake.pings[0].log)
}
