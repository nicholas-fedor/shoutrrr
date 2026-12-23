package healthchecks_test

import (
	"cmp"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/incident/healthchecks"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ping is one ping the fake Healthchecks recorded.
type ping struct {
	// check is the check's UUID, or its ping key and slug joined by a slash.
	check string
	// state is the ping's state: success, start, fail, log, or an exit status.
	state string
	// runID is the ping's run ID, or empty for none.
	runID string
	// log is the part of the request body that Healthchecks keeps.
	log string
}

// fakeHealthchecks is an in-process Healthchecks server that answers pings as
// the Pinging API documents. It answers as Healthchecks.io does, or as a
// self-hosted server does, since the two differ.
type fakeHealthchecks struct {
	// checks counts the checks behind each UUID, or each ping key and slug
	// joined by a slash. Two checks can share a slug.
	checks map[string]int
	// pings holds the pings that reached a check, in order.
	pings []ping
	// received counts the bytes of every request body.
	received int
	// connections counts the connections clients opened.
	connections int
	// selfHosted makes the fake answer as a self-hosted server. Its ping
	// endpoint is under /ping, it finds a check UUID only in lower case, and
	// it answers a ping for an unknown check UUID with 404.
	selfHosted bool
	// rateLimited makes the fake ignore every ping as over the rate limit.
	rateLimited bool
	// mu guards the fields above, which the server's goroutines write.
	mu sync.Mutex
}

// cancelAfterReply is an HTTP client that ends the context of a send once the
// server's reply has arrived, before the send reads the reply's body.
type cancelAfterReply struct {
	// client sends the requests.
	client *http.Client
	// cancel ends the context of the send.
	cancel context.CancelFunc
}

// Values shared by the integration tests.
const (
	// checkUUID is the UUID of a check the fake Healthchecks knows.
	checkUUID = "5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278"
	// unknownUUID is the UUID of no check.
	unknownUUID = "00000000-0000-4000-8000-000000000000"
	// pingKey is the ping key of the project the fake Healthchecks knows.
	pingKey = "fqOOd6-F4MMNuCEnzTU01w"
	// runID is a run ID.
	runID = "123e4567-e89b-12d3-a456-426614174000"
	// hostedBodyLimit is how many bytes of a ping's body Healthchecks.io keeps.
	hostedBodyLimit = 100000
	// selfHostedBodyLimit is how many bytes of a ping's body a self-hosted
	// server keeps by default.
	selfHostedBodyLimit = 10000
	// plainUTF8 is the content type of the replies Healthchecks.io gives.
	plainUTF8 = "text/plain; charset=utf-8"
	// htmlUTF8 is the content type of every reply a self-hosted server gives,
	// its few words of text included.
	htmlUTF8 = "text/html; charset=utf-8"
)

// Patterns of the paths the Pinging API routes, each with an optional state.
var (
	// hostedUUIDPath matches a ping by check UUID on Healthchecks.io, which
	// takes the UUID in either case.
	hostedUUIDPath = regexp.MustCompile(`^/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})(?:/(start|fail|log|[0-9]+))?$`)
	// hostedSlugPath matches a ping by ping key and slug on Healthchecks.io,
	// which routes only a ping key of the length it gives out.
	hostedSlugPath = regexp.MustCompile(`^/([-_A-Za-z0-9]{22})/([-_a-z0-9]+)(?:/(start|fail|log|[0-9]+))?$`)
	// selfHostedUUIDPath matches a ping by check UUID on a self-hosted server,
	// which routes the UUID only in lower case.
	selfHostedUUIDPath = regexp.MustCompile(`^/ping/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:/(start|fail|log|[0-9]+))?$`)
	// selfHostedSlugPath matches a ping by ping key and slug on a self-hosted
	// server.
	selfHostedSlugPath = regexp.MustCompile(`^/ping/([-_A-Za-z0-9]+)/([-_a-z0-9]+)(?:/(start|fail|log|[0-9]+))?$`)
)

// ServeHTTP answers one ping.
//
// Parameters:
//   - w: the writer for the reply.
//   - r: the ping request.
func (f *fakeHealthchecks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.received += len(body)

	uuidPath, slugPath, bodyLimit := hostedUUIDPath, hostedSlugPath, hostedBodyLimit
	if f.selfHosted {
		uuidPath, slugPath, bodyLimit = selfHostedUUIDPath, selfHostedSlugPath, selfHostedBodyLimit
	}

	var (
		check, state string
		bySlug       bool
	)

	if match := uuidPath.FindStringSubmatch(r.URL.Path); match != nil {
		check, state = strings.ToLower(match[1]), match[2]
	} else if match := slugPath.FindStringSubmatch(r.URL.Path); match != nil {
		check, state, bySlug = match[1]+"/"+match[2], match[3], true
	}

	if check == "" {
		f.replyUnrouted(w)

		return
	}

	w.Header().Set("Content-Type", plainUTF8)

	if f.selfHosted {
		w.Header().Set("Content-Type", htmlUTF8)
	}

	if status, err := strconv.Atoi(state); err == nil && status > 255 {
		reply(w, http.StatusBadRequest, "invalid url format")

		return
	}

	created := false

	switch count := f.checks[check]; {
	case f.rateLimited && bySlug:
		reply(w, http.StatusTooManyRequests, "rate limit exceeded")

		return
	case f.rateLimited:
		reply(w, http.StatusOK, "OK (rate limited)")

		return
	case count > 1:
		reply(w, http.StatusConflict, "ambiguous slug")

		return
	case count == 1:
	case bySlug && r.URL.Query().Get("create") == "1":
		f.checks[check] = 1
		created = true
	case bySlug || f.selfHosted:
		reply(w, http.StatusNotFound, "not found")

		return
	default:
		// Healthchecks.io answers a ping for an unknown check UUID with
		// success.
		reply(w, http.StatusOK, "OK (not found)")

		return
	}

	f.pings = append(f.pings, ping{
		check: check,
		state: cmp.Or(state, "success"),
		runID: r.URL.Query().Get("rid"),
		log:   string(body[:min(len(body), bodyLimit)]),
	})

	w.Header().Set("Ping-Body-Limit", strconv.Itoa(bodyLimit))

	if created {
		reply(w, http.StatusCreated, "Created")

		return
	}

	reply(w, http.StatusOK, "OK")
}

// recorded returns the pings that reached a check so far.
//
// Returns:
//   - []ping: a copy of the pings, in order.
func (f *fakeHealthchecks) recorded() []ping {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.pings)
}

// replyUnrouted answers a request that no route matches. Healthchecks.io
// answers it in plain text. A self-hosted server gives its error page.
//
// Parameters:
//   - w: the writer for the reply.
func (f *fakeHealthchecks) replyUnrouted(w http.ResponseWriter) {
	if f.selfHosted {
		w.Header().Set("Content-Type", htmlUTF8)
		reply(w, http.StatusNotFound, "<!doctype html>\n<html lang=\"en\">\n<head>\n  <title>Not Found</title>\n</head>\n</html>\n")

		return
	}

	w.Header().Set("Content-Type", "text/plain")
	reply(w, http.StatusBadRequest, "invalid url format")
}

// reply writes a status and a body.
//
// Parameters:
//   - w: the writer for the reply.
//   - status: the status code.
//   - body: the body.
func reply(w http.ResponseWriter, status int, body string) {
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// newTestService starts a fake Healthchecks and returns a service that pings
// it. The service URL is the fake's address followed by path and query, as a
// check's ping URL with the service's scheme would be.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Healthchecks.
//   - pathAndQuery: the path of the check's ping URL, with any query.
//
// Returns:
//   - *healthchecks.Service: the service.
func newTestService(t *testing.T, fake *fakeHealthchecks, pathAndQuery string) *healthchecks.Service {
	t.Helper()

	if fake.checks == nil {
		fake.checks = map[string]int{checkUUID: 1}
	}

	server := httptest.NewUnstartedServer(fake)
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			fake.mu.Lock()
			defer fake.mu.Unlock()

			fake.connections++
		}
	}
	server.StartTLS()

	return newServiceFor(t, server, pathAndQuery)
}

// newServiceFor returns a service that pings a TLS server through the server's
// own client. The server closes when the test ends.
//
// Parameters:
//   - t: the test.
//   - server: the server, already started.
//   - pathAndQuery: the path of the check's ping URL, with any query.
//
// Returns:
//   - *healthchecks.Service: the service.
func newServiceFor(t *testing.T, server *httptest.Server, pathAndQuery string) *healthchecks.Service {
	t.Helper()
	t.Cleanup(server.Close)

	serviceURL, err := url.Parse("healthchecks://" + server.Listener.Addr().String() + pathAndQuery)
	require.NoError(t, err)

	service := &healthchecks.Service{}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))
	service.SetHTTPClient(server.Client())

	return service
}

// TestIntegrationJobRun verifies that one service URL reports a whole run of a
// job to Healthchecks.io. The start ping and the result share a run ID. The
// result is the job's exit status. Every ping travels on one connection, since
// each reply is read to its end.
func TestIntegrationJobRun(t *testing.T) {
	t.Parallel()

	fake := &fakeHealthchecks{}
	service := newTestService(t, fake, "/"+checkUUID+"?title=Nightly+backup")

	require.NoError(t, service.Send("starting", &types.Params{"state": "start", "rid": runID}))
	require.NoError(t, service.Send("12 GB copied", &types.Params{"state": "0", "rid": runID}))
	require.NoError(t, service.Send("repository locked", &types.Params{"state": "3"}))

	assert.Equal(t, []ping{
		{check: checkUUID, state: "start", runID: runID, log: "Nightly backup\nstarting"},
		{check: checkUUID, state: "0", runID: runID, log: "Nightly backup\n12 GB copied"},
		{check: checkUUID, state: "3", runID: "", log: "Nightly backup\nrepository locked"},
	}, fake.recorded())

	fake.mu.Lock()
	defer fake.mu.Unlock()

	assert.Equal(t, 1, fake.connections)
}

// TestIntegrationSelfHosted verifies pings to a self-hosted server, whose ping
// endpoint has a base path. A check UUID written in upper case reaches its
// check, which such a server finds only in lower case.
func TestIntegrationSelfHosted(t *testing.T) {
	t.Parallel()

	// tests lists the paths of ping URLs that reach the check.
	tests := []struct {
		name string
		path string
	}{
		{name: "check UUID", path: "/ping/" + checkUUID},
		{name: "check UUID in upper case", path: "/ping/" + strings.ToUpper(checkUUID)},
		{name: "slash after the check", path: "/ping/" + checkUUID + "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeHealthchecks{selfHosted: true}
			service := newTestService(t, fake, tt.path)

			require.NoError(t, service.Send("Message", &types.Params{"level": "error"}))
			assert.Equal(t, []ping{{check: checkUUID, state: "fail", runID: "", log: "Message"}}, fake.recorded())
		})
	}
}

// TestIntegrationSlugCreatesCheck verifies that a ping key URL with create
// makes its check on the first ping and pings the same check afterwards.
func TestIntegrationSlugCreatesCheck(t *testing.T) {
	t.Parallel()

	// tests lists the servers to ping, with the base path of each.
	tests := []struct {
		name       string
		base       string
		selfHosted bool
	}{
		{name: "Healthchecks.io", base: "", selfHosted: false},
		{name: "self-hosted", base: "/ping", selfHosted: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeHealthchecks{selfHosted: tt.selfHosted}
			service := newTestService(t, fake, tt.base+"/"+pingKey+"/database-backup?create=yes")

			require.NoError(t, service.Send("first", nil))
			require.NoError(t, service.Send("second", &types.Params{"state": "fail"}))

			assert.Equal(t, []ping{
				{check: pingKey + "/database-backup", state: "success", runID: "", log: "first"},
				{check: pingKey + "/database-backup", state: "fail", runID: "", log: "second"},
			}, fake.recorded())
		})
	}
}

// TestIntegrationIgnoredPings verifies that a ping Healthchecks.io answers
// with success but does not record fails the send with its reason.
func TestIntegrationIgnoredPings(t *testing.T) {
	t.Parallel()

	// tests lists sends with the error each one returns.
	tests := []struct {
		name        string
		path        string
		wantErr     string
		rateLimited bool
	}{
		{name: "unknown check UUID", path: "/" + unknownUUID, wantErr: "healthchecks ignored the ping: not found"},
		{name: "unknown check UUID with a state", path: "/" + unknownUUID + "?state=log", wantErr: "healthchecks ignored the ping: not found"},
		{name: "over the rate limit", path: "/" + checkUUID, rateLimited: true, wantErr: "healthchecks ignored the ping: rate limited"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeHealthchecks{rateLimited: tt.rateLimited}

			err := newTestService(t, fake, tt.path).Send("Message", nil)

			require.ErrorIs(t, err, healthchecks.ErrPingIgnored)
			require.EqualError(t, err, tt.wantErr)
			assert.Empty(t, fake.recorded())
		})
	}
}

// TestIntegrationSignInPage verifies that a send fails when a proxy in front of
// Healthchecks answers the ping with its sign-in page and never passes it on.
func TestIntegrationSignInPage(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", htmlUTF8)
		reply(w, http.StatusOK, "<!doctype html>\n<html lang=\"en\">\n<head>\n  <title>Sign in</title>\n</head>\n</html>\n")
	}))

	err := newServiceFor(t, server, "/ping/"+checkUUID).Send("Message", nil)

	require.ErrorIs(t, err, healthchecks.ErrPingUnconfirmed)
}

// TestIntegrationMalformedTrailer verifies that the error for a success reply
// with a malformed trailer does not repeat the check's UUID from the trailer.
func TestIntegrationMalformedTrailer(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)

		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}

		defer func() { _ = conn.Close() }()

		_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nOK\r\n0\r\n"+r.URL.Path+"\r\n\r\n")
		assert.NoError(t, err)
	}))

	err := newServiceFor(t, server, "/ping/"+checkUUID).Send("Message", nil)

	require.ErrorContains(t, err, "reading reply")
	assert.NotContains(t, err.Error(), checkUUID)
}

// TestIntegrationRefusedPings verifies that a ping Healthchecks refuses fails
// the send with the status and the reason Healthchecks gives.
func TestIntegrationRefusedPings(t *testing.T) {
	t.Parallel()

	// tests lists sends with the end of the error each one returns.
	tests := []struct {
		checks      map[string]int
		name        string
		path        string
		wantErr     string
		selfHosted  bool
		rateLimited bool
	}{
		{
			name:    "unknown slug without create",
			path:    "/" + pingKey + "/database-backup",
			wantErr: "404 Not Found: not found",
		},
		{
			name:    "slug that two checks share",
			path:    "/" + pingKey + "/database-backup",
			checks:  map[string]int{pingKey + "/database-backup": 2},
			wantErr: "409 Conflict: ambiguous slug",
		},
		{
			name:        "slug over the rate limit",
			path:        "/" + pingKey + "/database-backup",
			checks:      map[string]int{pingKey + "/database-backup": 1},
			rateLimited: true,
			wantErr:     "429 Too Many Requests: rate limit exceeded",
		},
		{
			name:    "base path that Healthchecks.io does not have",
			path:    "/ping/" + checkUUID,
			wantErr: "400 Bad Request: invalid url format",
		},
		{
			name:       "unknown check UUID on a self-hosted server",
			path:       "/ping/" + unknownUUID,
			selfHosted: true,
			wantErr:    "404 Not Found: not found",
		},
		{
			name:       "self-hosted server without its base path",
			path:       "/" + checkUUID,
			selfHosted: true,
			wantErr:    "404 Not Found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeHealthchecks{checks: tt.checks, selfHosted: tt.selfHosted, rateLimited: tt.rateLimited}

			err := newTestService(t, fake, tt.path).Send("Message", nil)

			require.ErrorIs(t, err, healthchecks.ErrUnexpectedStatus)
			require.EqualError(t, err, "server returned unexpected status: "+tt.wantErr)
			assert.Empty(t, fake.recorded())
		})
	}
}

// TestIntegrationLongMessage verifies that a message longer than Healthchecks
// keeps is sent whole. A self-hosted server keeps its first 10000 bytes.
func TestIntegrationLongMessage(t *testing.T) {
	t.Parallel()

	fake := &fakeHealthchecks{selfHosted: true}
	service := newTestService(t, fake, "/ping/"+checkUUID)
	message := strings.Repeat("a", selfHostedBodyLimit) + "the end"

	require.NoError(t, service.Send(message, nil))

	pings := fake.recorded()
	require.Len(t, pings, 1)
	assert.Equal(t, strings.Repeat("a", selfHostedBodyLimit), pings[0].log)

	fake.mu.Lock()
	defer fake.mu.Unlock()

	assert.Equal(t, len(message), fake.received)
}

// Do sends a request and ends the context of the send once the reply arrives.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply, whose body is not read yet.
//   - error: the error of the request.
func (c *cancelAfterReply) Do(req *http.Request) (*http.Response, error) {
	res, err := c.client.Do(req)

	c.cancel()

	return res, err
}

// TestIntegrationCutOffReply verifies that a send fails when a success reply
// ends before it can be read. Such a reply cannot say whether Healthchecks
// recorded the ping.
func TestIntegrationCutOffReply(t *testing.T) {
	t.Parallel()

	// header starts a reply that declares the 14 bytes of "OK (not found)".
	const header = "HTTP/1.1 200 OK\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: 14\r\n\r\n"

	t.Run("context ends before the body arrives", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Length", "14")
			w.WriteHeader(http.StatusOK)

			if !assert.NoError(t, http.NewResponseController(w).Flush()) {
				return
			}

			<-r.Context().Done()
		}))

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		service := newServiceFor(t, server, "/"+checkUUID)
		service.SetHTTPClient(&cancelAfterReply{client: server.Client(), cancel: cancel})

		err := service.SendContext(ctx, "Message", nil)

		require.ErrorIs(t, err, context.Canceled)
		assert.NotErrorIs(t, err, healthchecks.ErrPingIgnored)
	})

	t.Run("connection closes inside the body", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			conn, buffered, err := http.NewResponseController(w).Hijack()
			if !assert.NoError(t, err) {
				return
			}

			defer func() { _ = conn.Close() }()

			_, _ = buffered.WriteString(header + "OK (not fou")
			_ = buffered.Flush()
		}))

		err := newServiceFor(t, server, "/"+checkUUID).Send("Message", nil)

		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.NotErrorIs(t, err, healthchecks.ErrPingIgnored)
	})
}
