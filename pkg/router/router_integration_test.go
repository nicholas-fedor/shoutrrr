package router_test

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/generators/basic"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	mockTypes "github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
)

// netKind is how a service reaches the network.
type netKind int

// fixture is a valid service URL for one scheme. Every value in secrets appears in
// url and must never show up in errors or logs.
type fixture struct {
	scheme  string
	url     string
	kind    netKind
	secrets []string
	status  int    // response status for the injected client; defaults to 200
	body    string // response body for the injected client; defaults to "{}"
	// contentType is the content type of the injected client's responses. It
	// defaults to "application/json".
	contentType string
	// serverKey is the query key that holds the base URL of the server the
	// service sends to, for a service that does not send to its URL host.
	serverKey string
	// refusal is the provider's reply to a message it refuses, in the format that
	// the provider documents. Each text that the service shows from it is
	// [refusalText]. It is empty for a service that shows none or only error codes.
	refusal string
	// randomized is true when two sends of the same message differ throughout their
	// requests, as an encrypted message does. The checks that compare two sends skip it.
	randomized bool
}

// env holds the injected client, dialer and logger for one contract case.
type env struct {
	fx     *fixture
	client *mockTypes.MockHTTPClient
	dials  atomic.Int32
	// markedDials counts dials whose context carries [contextMarker].
	markedDials atomic.Int32
	// canceledOps counts marked requests and dials that ended with the caller's cancellation.
	canceledOps atomic.Int32
	logs        *syncBuffer
	logger      *log.Logger
	sendErr     error
	panicMsg    string
	// stop ends when the test ends, which releases held requests and dials.
	stop <-chan struct{}
	// dialed holds the address of each dial, guarded by dialMu.
	dialed []string
	// dialMu guards dialed.
	dialMu sync.Mutex
	// sent holds each request through the injected client as its method, URL,
	// headers, and body, in order, when recordSent is set.
	sent []string
	// sentMu guards sent.
	sentMu sync.Mutex
	// holdMarked makes marked requests and dials wait until their context ends.
	holdMarked bool
	// recordSent makes requests through the injected client add themselves to
	// sent.
	recordSent bool
}

// syncBuffer is a goroutine-safe log sink.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

// httpClientFunc adapts a function to [types.HTTPClient].
type httpClientFunc func(*http.Request) (*http.Response, error)

// logFunc adapts a function that receives a warning's message to
// [logging.Logger], as its own slog handler.
type logFunc func(msg string)

// sendOutcome is the result of a send that may panic.
type sendOutcome struct {
	// err is the send's error.
	err error
	// panicMsg describes the panic, or is empty when Send returned.
	panicMsg string
}

// skipVerifyURLs are the service URLs for a server whose certificate cannot be
// verified.
type skipVerifyURLs struct {
	// base points at the server without skipping verification.
	base string
	// skip is base with skiptlsverify=yes.
	skip string
}

// spaceReader is an endless source of spaces, which JSON decoders skip as
// whitespace, so only the amount read tells an oversized body apart.
type spaceReader struct{}

// countedBody is a response body that records how many bytes were read from it.
type countedBody struct {
	// r is the body's content.
	r io.Reader
	// read is the number of bytes read so far.
	read *atomic.Int64
}

// endTrackedBody is a response body that records whether it was read to its
// end before it was closed.
type endTrackedBody struct {
	// r is the body's content.
	r *bytes.Reader
	// closed is true once Close was called.
	closed atomic.Bool
	// drainedAtClose is true when Close found nothing left to read.
	drainedAtClose atomic.Bool
}

// contextMarker keys a value on the caller's context, so a check can tell whether
// that context reached a request or dial.
type contextMarker struct{}

// failureKind classifies why a contract check failed.
type failureKind int

// failure is a contract check result; the zero value means the check passed.
type failure struct {
	kind   failureKind
	detail string
}

// knownFailure is an allowlist entry: the audit finding and the failure kind it
// is expected to produce.
type knownFailure struct {
	finding string
	kind    failureKind
}

// configVariant is a config that a check sends with in place of the fixture's,
// with the result of reading its own URL back.
type configVariant struct {
	// config is the variant's config.
	config types.ServiceConfig
	// readBack is the config read back from the variant's own URL, or nil when
	// reading it back failed.
	readBack types.ServiceConfig
	// readBackErr is the error from reading the variant's own URL back.
	readBackErr error
	// name describes the variant in failure messages.
	name string
}

// pathReference holds what the path_segments check compares a request with,
// taken from the baseline send of one field.
type pathReference struct {
	// queryKeys holds the sorted query keys of each baseline request.
	queryKeys [][]string
	// urls holds the URLs of the baseline requests.
	urls []*url.URL
	// hostField reports whether the field names the server, which changes the
	// request host.
	hostField bool
	// subpath reports whether the field holds several path segments by design.
	subpath bool
}

// variantSend records what a send with a config variant did.
type variantSend struct {
	// err is the send's error.
	err error
	// endpoints holds the scheme, host, and path of each request through the
	// injected client in order. The distinct addresses the send dialed follow,
	// sorted.
	endpoints []string
	// urls holds the URL of each request through the injected client, in
	// order.
	urls []*url.URL
	// sent holds the method, URL, headers, and body of each request through the
	// injected client, in order.
	sent []string
	// requests counts requests through the injected client,
	// http.DefaultTransport, or another transport.
	requests int64
	// dials counts dials through the injected dialer.
	dials int32
}

const (
	netHTTP netKind = iota // uses the injected types.HTTPClient
	netTCP                 // uses the injected DialContext
	netNone                // performs no network I/O
)

// Contract checks run against every registered scheme.
const (
	checkInitializeNoIO    = "initialize_no_io"
	checkSendUsesInjection = "send_uses_injection"
	checkReservedParams    = "reserved_params"
	// checkParamsDoNotPersist verifies that params change only the send they are passed to.
	checkParamsDoNotPersist = "params_do_not_persist"
	checkNilHTTPClient      = "nil_http_client"
	// checkTypedNilHTTPClient repeats the nil client check with a nil *http.Client,
	// which is a non-nil types.HTTPClient interface value.
	checkTypedNilHTTPClient = "typed_nil_http_client"
	// checkNilPointerHTTPClient verifies that an injected client that is a nil
	// pointer of another type fails the send with types.ErrNilHTTPClient.
	checkNilPointerHTTPClient = "nil_pointer_http_client"
	// checkClientFieldOrder verifies that a service's exported client field and
	// SetHTTPClient follow last-write-wins.
	checkClientFieldOrder = "client_field_order"
	checkNoSecretLeaks    = "no_secret_leaks"
	// checkNoSecretLeaksDefault repeats the leak check with each service's own
	// default HTTP client, as used by consumers that do not inject one.
	checkNoSecretLeaksDefault = "no_secret_leaks_default_client"
	// checkNoSecretLeaksMalformed repeats the leak check with a server that
	// repeats each request in a reply net/http cannot parse.
	checkNoSecretLeaksMalformed = "no_secret_leaks_malformed_reply"
	// checkNoSecretLeaksEchoed repeats the leak check with a server that repeats
	// each request in an error page, in the provider's own error format and in
	// the text after the status code.
	checkNoSecretLeaksEchoed = "no_secret_leaks_echoed_reply"
	// checkSendUsesContext verifies that the context passed to the router's
	// SendContext reaches every request and dial a service makes.
	checkSendUsesContext = "send_uses_context"
	// checkStandardKeyNames verifies that TLS options use the standard key names.
	checkStandardKeyNames = "standard_key_names"
	// checkKeyDescriptions verifies that every config key has a description.
	checkKeyDescriptions = "key_descriptions"
	// checkURLParts verifies that every url tag on a config field names a part
	// of a URL.
	checkURLParts = "url_parts"
	// checkDeprecatedFields verifies that deprecated config fields have valid
	// tags and reach the config URL under their replacement's key.
	checkDeprecatedFields = "deprecated_fields"
	// checkSendBudget verifies that a send without a deadline is bounded by the
	// service's own send budget.
	checkSendBudget = "send_budget"
	// checkSendKeepsDeadline verifies that a caller's deadline reaches every
	// request and dial of a send unchanged.
	checkSendKeepsDeadline = "send_keeps_deadline"
	// checkPlaintextWarning verifies that a service with a disabletls option
	// warns once when its sends go out without TLS.
	checkPlaintextWarning = "plaintext_warning"
	// checkLeveledLogs verifies that a service logs only leveled records at
	// Debug, Info, or Warn, without "Warning:" in their messages.
	checkLeveledLogs = "leveled_logs"
	// checkConflictingKeys verifies that a URL giving one config key in two
	// spellings is rejected.
	checkConflictingKeys = "conflicting_keys"
	// checkUnknownParams verifies that a send param that is neither a config
	// key nor reserved fails the send.
	checkUnknownParams = "unknown_params"
	// checkUnknownKeys verifies that a URL query key that is not a config key is
	// rejected.
	checkUnknownKeys = "unknown_keys"
	// checkGeneratedURL verifies that the basic generator builds the fixture's
	// URL from its settings.
	checkGeneratedURL = "generated_url"
	// checkCheckedConfig verifies that a send whose config fails the checks of
	// reading its URL fails without a request or dial.
	checkCheckedConfig = "checked_config"
	// checkSendLikeReadBack verifies that a send with a config whose URL reads
	// back does what a send with the read-back config does.
	checkSendLikeReadBack = "send_like_read_back"
	// checkPathSegments verifies that a config value stays in its segments of
	// each request path, whatever slashes, dots, or URL delimiters it holds.
	checkPathSegments = "path_segments"
	// checkEmptyListElements verifies that a list setting with an empty
	// element reads back and sends as the list without it.
	checkEmptyListElements = "empty_list_elements"
	// checkRedirectFails verifies that a send answered with a redirect status
	// that the client did not follow fails with an error naming the status.
	checkRedirectFails = "redirect_fails"
	// checkCutOffReply verifies that a success reply that cannot be read counts
	// as sent, except for the services that need the reply.
	checkCutOffReply = "cut_off_reply"
	// checkNoOutcomeReply verifies that a success reply that does not say
	// whether the message was accepted fails the send of a service that needs
	// the reply.
	checkNoOutcomeReply = "no_outcome_reply"
	// checkCutOffErrorReply verifies that a send answered with an error status
	// and a body that cannot be read fails with an error naming the status and
	// matching the read error when the service read the body.
	checkCutOffErrorReply = "cut_off_error_reply"
	// checkRefusalNamesStatus verifies that a send answered with an error status
	// and the provider's error reply fails with an error naming the status.
	checkRefusalNamesStatus = "refusal_names_status"
	// checkRequestBodyReplayable verifies that each request body declares its
	// length and can be read again through GetBody, so a redirect or retry can
	// send it again.
	checkRequestBodyReplayable = "request_body_replayable"
	// checkExplicitDefaults verifies that a config key set to its default in
	// the URL still counts as set after its config's URL is read back, so the
	// level param leaves it alone.
	checkExplicitDefaults = "explicit_defaults"
	// checkConfigOnlyService verifies that a service built with only its
	// config, without Initialize, sends at every level as the service that
	// Initialize built from the same URL.
	checkConfigOnlyService = "config_only_service"
	// checkURLReplacesConfig verifies that reading a URL leaves nothing of what
	// the config held before.
	checkURLReplacesConfig = "url_replaces_config"
)

// Checks that run against the services that let users skip TLS certificate
// verification over HTTP.
const (
	// checkSkipTLSVerifyURL verifies that skiptlsverify in the URL reaches a
	// server with an unverifiable certificate, and that nothing does without it.
	checkSkipTLSVerifyURL = "skip_tls_verify_url"
	// checkSkipTLSVerifyParams verifies that skiptlsverify in the send params
	// reaches a server with an unverifiable certificate.
	checkSkipTLSVerifyParams = "skip_tls_verify_params"
	// checkInsecureWarning verifies that the shared warning is logged once for
	// the insecure default client and never for an injected client.
	checkInsecureWarning = "insecure_warning"
	// checkSkipTLSVerifyDeprecated verifies that a deprecated field that
	// skiptlsverify replaces, set in code, reaches a server with an
	// unverifiable certificate.
	checkSkipTLSVerifyDeprecated = "skip_tls_verify_deprecated_field"
)

// Failure kinds, one per distinct way a check can fail.
const (
	failNone                 failureKind = iota // the check passed
	failInit                                    // the fixture failed to initialize
	failInitIO                                  // Initialize performed network I/O
	failPanic                                   // Send panicked
	failDefaultTransport                        // Send used http.DefaultTransport
	failNotInjected                             // Send skipped the injected client or dialer
	failUnexpectedIO                            // a service without network access performed I/O
	failRejectedParams                          // a send with the reserved params failed
	failInjectedAfterNil                        // the injected client was still used after SetHTTPClient(nil)
	failNoFallbackRequest                       // no request went through the default client after SetHTTPClient(nil)
	failSecretLeak                              // a secret appeared in errors or logs
	failParamsPersisted                         // Send with params changed the service configuration
	failNoDefaultRequest                        // no request went through the service's default client
	failContextDropped                          // a request or dial did not carry the caller's context
	failCancelIgnored                           // a request or dial did not end when the caller canceled
	failNonStandardKey                          // a TLS option uses a key name other than the standard one
	failMissingDescription                      // a config key has no description
	failInvalidURLPart                          // a url tag names no part of a URL
	failDeprecatedField                         // a deprecated field has an invalid tag or is lost in the config URL
	failBudget                                  // a request or dial lacked the service's send budget as its deadline
	failUnverifiedAccepted                      // a request reached a server whose certificate was not verified
	failSkipIgnored                             // skiptlsverify did not let a request reach the server
	failWarningCount                            // the insecure warning was not logged exactly once
	failWarnedInjected                          // the insecure warning was logged for an injected client
	failClientFieldOrder                        // a send used the wrong one of the client field and the injected client
	failDeadlineChanged                         // a request or dial did not carry the caller's deadline
	failNilClientUnreported                     // a send through a nil injected client did not report types.ErrNilHTTPClient
	failUnleveledLog                            // a service logged text without a level, or "Warning:" in a message
	failSendFailed                              // a send failed though its transport works
	failConflictAccepted                        // a URL with one config key in two spellings was accepted
	failUnknownParamAccepted                    // a send with an unknown param did not fail as an unknown config key
	failUnknownKeyAccepted                      // a URL with an unknown query key was not rejected
	failGeneratedURLDiffers                     // the basic generator gave no URL or another one
	failUncheckedConfig                         // a send with an invalid config succeeded or made a request or dial
	failReadBackDiffers                         // a config read back from its URL lost an enum value or sent differently
	failPathSegmentLeft                         // a config value left its segment of a request path
	failEmptyElementKept                        // a list with an empty element read back or sent unlike the list without it
	failRedirectAccepted                        // a send answered with a redirect status succeeded
	failRedirectUnreported                      // a send answered with a redirect status failed without naming the status
	failCutOffReplyFailed                       // a send failed because its success reply could not be read
	failCutOffReplyAccepted                     // a send succeeded without the reply that says whether it was accepted
	failNoOutcomeAccepted                       // a send succeeded although its reply did not say whether the message was accepted
	failErrorReplyAccepted                      // a send answered with an error status and an unreadable body succeeded
	failErrorReplyUnreported                    // a send answered with an error status and an unreadable body failed without naming the status
	failErrorReplyCauseLost                     // a send answered with an error status and an unreadable body it read failed without matching the read error
	failRefusalAccepted                         // a send answered with an error status and the provider's error reply succeeded
	failRefusalUnreported                       // a send answered with an error status and the provider's error reply failed without naming the status
	failBodyUnsized                             // a request body did not declare its length
	failBodyNotReplayable                       // a request body could not be read again through GetBody
	failExplicitDefaultLost                     // a key set to its default sent differently once its config's URL was read back
	failConfigOnlyDiffers                       // a service built with only its config sent differently than the initialized service
	failRefusalHidden                           // the error of a refused send leaves out what the provider said
	failConfigKept                              // a config read from a URL kept a value it held before
)

// cancelAfter is when the context check cancels the caller's context.
const cancelAfter = time.Second

// oversizedBodySize is the size of the response bodies served by
// TestIntegrationResponseBodyLimit, far past [httpbody.MaxSize].
const oversizedBodySize = 8 * httpbody.MaxSize

// pathSegmentMarker is the plain value the path_segments check first sets a
// string config field to. It is distinct, so the check can find it in a
// request URL.
const pathSegmentMarker = "pathsegx"

// sampleText is the text the contract checks set a string field, or the
// element of a string-list field, to when they need a value of their own.
const sampleText = "contract"

// roomJIDSample is a valid XMPP room JID, the element the empty_list_elements
// check gives XMPP's rooms, which the fixtures leave empty.
const roomJIDSample = "room@conference.example.invalid"

// refusalText is the text in a fixture's refusal that stands for the provider's
// own words.
const refusalText = "REFUSAL"

// requestPartCount is the number of parts of a request that the
// no_secret_leaks_echoed_reply check repeats, each in a reply of its own.
const requestPartCount = 5

// comparingChecks lists the checks that compare the requests of two sends.
var comparingChecks = []string{checkSendLikeReadBack, checkEmptyListElements, checkExplicitDefaults, checkConfigOnlyService}

// pathSegmentSuffixes follow a field's plain value in the values the
// path_segments check sends. Each would leave its segment of a request path
// that a service built from the value without escaping and checking it.
var pathSegmentSuffixes = []string{"/../../evil", "/evil", "?evil=1", "#evil"}

// subpathFields lists, by scheme, the config fields that hold several
// segments of a request path by design, such as a server's base path. The
// path_segments check lets them change the number of segments, but not hold a
// "." or ".." segment.
var subpathFields = map[string][]string{
	"bark":          {"Path"},
	"fluxer":        {"BasePath"},
	"googlechat":    {"Path"},
	"gotify":        {"Path"},
	"hangouts":      {"Path"},
	"healthchecks":  {"Path"},
	"homeassistant": {"Path"},
	"ntfy":          {"Topic"},
}

// replyNeeded lists the schemes whose send fails when its success reply cannot
// be read. Matrix reads the room ID from the reply to its
// join. The others learn only from the reply whether the provider took the
// message.
var replyNeeded = []string{"healthchecks", "join", "lark", "matrix", "signalgrid", "wecom"}

// wholeReplyNeeded lists the schemes whose send fails when its success reply is
// larger than [httpbody.MaxSize]. Matrix fails on the reply to its join, before
// it sends the message. An oversized reply to the message itself counts as sent.
// Slack's webhook accepts only the text "ok". Healthchecks accepts only "OK" and
// "Created". The others learn only from the decoded reply whether the provider
// took the message. Signalgrid is not here, because it finds the outcome at the
// start of the reply.
var wholeReplyNeeded = []string{"healthchecks", "join", "lark", "matrix", "slack", "wecom"}

// invalidHosts are hosts that no service URL can hold, which the
// checked_config check gives a config's Host field in turn.
//
// Brackets may enclose only an IPv6 address, and a port must be 1 to 65535. A
// host name cannot hold a space. Each is invalid whether the field holds the
// port or the config keeps it apart.
var invalidHosts = []string{"[srv.example]", "srv.example:99999", "srv example"}

// contractLevels are the message levels that the explicit_defaults and
// config_only_service checks send at.
var contractLevels = []types.MessageLevel{types.Debug, types.Info, types.Warning, types.Error}

// basicCredentials matches HTTP Basic credentials and captures their base64, in
// which the leak checks look for a secret.
var basicCredentials = regexp.MustCompile(`Basic ([A-Za-z0-9+/]+=*)`)

// undefinedEnumValues are values that no enum of a service defines, which the
// checked_config check gives each enum field in turn.
//
// One lies below every enum and one past the last value of each.
var undefinedEnumValues = []int{-1, 99}

// inferredEnumFields lists, by scheme, the enum fields whose value 0 leaves the
// choice to the service. The send_like_read_back check lets such a field read
// back with the value that the service chose.
var inferredEnumFields = map[string][]string{
	"smtp": {"Auth"},
}

// listSamples gives, by scheme and field, the element the empty_list_elements
// check gives a string-list field that the fixture leaves empty and that does
// not accept [sampleText].
var listSamples = map[string]map[string]string{
	"discord": {"Mentions": "here"},
	"xmpp":    {"Rooms": roomJIDSample},
	"xmpps":   {"Rooms": roomJIDSample},
}

// serverHostSchemes lists the schemes whose URL host is the server they connect
// to, which the host and port tests read with other hosts and ports.
var serverHostSchemes = []string{
	"bark", "fluxer", "generic", "gotify", "healthchecks", "homeassistant", "matrix", "mattermost",
	"mqtt", "mqtts", "ntfy", "opsgenie", "pagerduty", "rocketchat", "signal", "smtp", "xmpp", "xmpps", "zulip",
}

// fixedHostSchemes lists the schemes whose provider has fixed hosts, so any
// other host in the URL would receive the service's credentials.
var fixedHostSchemes = []string{"googlechat", "hangouts", "lark"}

// fixtures covers every scheme returned by router.SupportedSchemas.
// Configurable hosts use the reserved .invalid TLD.
var fixtures = []*fixture{
	{
		scheme:  "bark",
		url:     "bark://:SECRETbarkDEVICEKEY@bark.example.invalid/",
		secrets: []string{"SECRETbarkDEVICEKEY"},
		body:    `{"code":200,"message":"success"}`,
		refusal: `{"code":400,"message":"REFUSAL","timestamp":1}`,
	},
	{
		scheme:  "discord",
		url:     "discord://SECRETdiscordTOKEN@123456789012345678",
		secrets: []string{"SECRETdiscordTOKEN"},
		status:  http.StatusNoContent,
		refusal: `{"code":10015,"message":"REFUSAL"}`,
	},
	{
		// A webhook of a self-hosted instance, as the Fluxer app shows it.
		// Every option is set. The checks then have a value of each to vary.
		scheme: "fluxer",
		url: "fluxer://chat.example.invalid/api/webhooks/1447000000000000001/SECRETfluxerTOKEN" +
			"?avatar=https%3A%2F%2Fimg.example.invalid%2Favatar.png&thread_id=1447000000000000002" +
			"&title=Contract&username=Contract+Bot",
		secrets: []string{"SECRETfluxerTOKEN"},
		status:  http.StatusNoContent,
	},
	{
		// A webhook whose URL names the API version.
		scheme:  "fluxer",
		url:     "fluxer://fluxer.example.invalid/api/v1/webhooks/1447000000000000003/SECRETfluxerVERSIONED",
		secrets: []string{"SECRETfluxerVERSIONED"},
		status:  http.StatusNoContent,
	},
	{
		scheme:  "generic",
		url:     "generic://hooks.example.invalid/webhook?@Authorization=Bearer%20SECRETgenericHEADER&$context=contract&token=SECRETgenericQUERY",
		secrets: []string{"SECRETgenericHEADER", "SECRETgenericQUERY"},
	},
	{
		scheme:  "googlechat",
		url:     "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=SECRETgchatKEY&threadkey=contract&token=SECRETgchatTOKEN",
		secrets: []string{"SECRETgchatKEY", "SECRETgchatTOKEN"},
		refusal: `{"error":{"code":400,"message":"REFUSAL","status":"INVALID_ARGUMENT"}}`,
	},
	{
		scheme: "gotify",
		// The token goes in the request URL, so the checks cover it there
		// instead of in the X-Gotify-Key header that Gotify sends by default.
		url:     "gotify://gotify.example.invalid/ASECRETgotifyTK?useheader=no",
		secrets: []string{"ASECRETgotifyTK"},
		body:    `{"id":1}`,
		refusal: `{"error":"REFUSAL","errorCode":400,"errorDescription":"REFUSAL"}`,
	},
	{
		scheme:  "hangouts",
		url:     "hangouts://chat.googleapis.com/v1/spaces/FOO/messages?key=SECREThangoutsKEY&token=SECREThangoutsTOKEN",
		secrets: []string{"SECREThangoutsKEY", "SECREThangoutsTOKEN"},
		refusal: `{"error":{"code":400,"message":"REFUSAL","status":"INVALID_ARGUMENT"}}`,
	},
	{
		// A self-hosted server's check, named by ping key and slug after the
		// base path. Every option is set. The checks then have a value of each
		// to vary.
		scheme: "healthchecks",
		url: "healthchecks://hc.example.invalid/ping/SECREThealthchecksPINGKEY/contract-check" +
			"?create=yes&rid=123e4567-e89b-12d3-a456-426614174000&state=start&title=Contract",
		secrets:     []string{"SECREThealthchecksPINGKEY"},
		body:        "OK",
		contentType: "text/plain; charset=utf-8",
	},
	{
		// A check named by its UUID, which is the secret of its ping URL.
		scheme:      "healthchecks",
		url:         "healthchecks://hc-ping.example.invalid/7ea17c4e-c5a1-4b0d-9e55-0c0ffee0c4ec",
		secrets:     []string{"7ea17c4e-c5a1-4b0d-9e55-0c0ffee0c4ec"},
		body:        "OK",
		contentType: "text/plain; charset=utf-8",
	},
	{
		scheme:  "homeassistant",
		url:     "homeassistant://SECREThassTOKEN@ha.example.invalid",
		secrets: []string{"SECREThassTOKEN"},
		body:    `[]`,
		refusal: `{"message":"REFUSAL"}`,
	},
	{
		scheme:  "ifttt",
		url:     "ifttt://SECRETiftttKEY/?events=event",
		secrets: []string{"SECRETiftttKEY"},
		status:  http.StatusNoContent,
	},
	{
		scheme:  "join",
		url:     "join://:SECRETjoinAPIKEY@join/?devices=device",
		secrets: []string{"SECRETjoinAPIKEY"},
		body:    `{"success":true}`,
		refusal: `{"success":false,"errorMessage":"REFUSAL"}`,
	},
	{
		scheme:  "lark",
		url:     "lark://open.larksuite.com/SECRETlarkTOKEN?secret=SECRETlarkSIGN",
		secrets: []string{"SECRETlarkTOKEN", "SECRETlarkSIGN"},
		body:    `{"code":0,"msg":"success"}`,
		refusal: `{"code":19001,"msg":"REFUSAL"}`,
	},
	{
		scheme:  "logger",
		url:     "logger://",
		kind:    netNone,
		secrets: nil,
	},
	{
		scheme:  "matrix",
		url:     "matrix://:SECRETmatrixTOKEN@matrix.example.invalid/?rooms=!ops:example.invalid",
		secrets: []string{"SECRETmatrixTOKEN"},
		// The join reads room_id and the message reads event_id.
		body:    `{"room_id":"!ops:example.invalid","event_id":"$contract"}`,
		refusal: `{"errcode":"M_FORBIDDEN","error":"REFUSAL"}`,
	},
	{
		scheme:  "mattermost",
		url:     "mattermost://contract@mattermost.example.invalid/SECRETmattermostTOKEN",
		secrets: []string{"SECRETmattermostTOKEN"},
	},
	{
		scheme:  "mqtt",
		url:     "mqtt://contract:SECRETmqttPASSWORD@broker.example.invalid:1883/contract/topic",
		kind:    netTCP,
		secrets: []string{"SECRETmqttPASSWORD"},
	},
	{
		scheme:  "mqtts",
		url:     "mqtts://contract:SECRETmqttsPASSWORD@broker.example.invalid:8883/contract/topic",
		kind:    netTCP,
		secrets: []string{"SECRETmqttsPASSWORD"},
	},
	{
		scheme:  "notifiarr",
		url:     "notifiarr://SECRETnotifiarrAPIKEY",
		secrets: []string{"SECRETnotifiarrAPIKEY"},
	},
	{
		scheme:  "ntfy",
		url:     "ntfy://contract:SECRETntfyPASSWORD@ntfy.example.invalid/topic",
		secrets: []string{"SECRETntfyPASSWORD"},
		refusal: `{"code":40301,"http":403,"error":"REFUSAL","link":"REFUSAL"}`,
	},
	{
		// An access token takes the place of the password.
		scheme:  "ntfy",
		url:     "ntfy://ntfy.example.invalid/topic?token=SECRETntfyTOKEN",
		secrets: []string{"SECRETntfyTOKEN"},
		refusal: `{"code":40301,"http":403,"error":"REFUSAL","link":"REFUSAL"}`,
	},
	{
		scheme:  "opsgenie",
		url:     "opsgenie://opsgenie.example.invalid/SECRETopsgenieKEY?responders=user:dummy",
		secrets: []string{"SECRETopsgenieKEY"},
		refusal: `{"message":"REFUSAL","took":0.1,"requestId":"contract","errors":{"message":"REFUSAL"}}`,
	},
	{
		scheme:  "pagerduty",
		url:     "pagerduty://events.example.invalid/5ec7e75ec7e75ec7e75ec7e75ec7e700",
		secrets: []string{"5ec7e75ec7e75ec7e75ec7e75ec7e700"},
		status:  http.StatusAccepted,
		refusal: `{"status":"invalid event","message":"REFUSAL","errors":["REFUSAL"]}`,
	},
	{
		scheme:  "pushbullet",
		url:     "pushbullet://SECRETpushbulletTOKENxxxxxxxxxxxxx",
		secrets: []string{"SECRETpushbulletTOKENxxxxxxxxxxxxx"},
		refusal: `{"error":{"type":"invalid_request","message":"REFUSAL"}}`,
	},
	{
		scheme:  "pushover",
		url:     "pushover://:SECRETpushoverTOKEN@SECRETpushoverUSER/?devices=device",
		secrets: []string{"SECRETpushoverTOKEN", "SECRETpushoverUSER"},
		body:    `{"status":1}`,
		refusal: `{"status":0,"errors":["REFUSAL"]}`,
	},
	{
		// End-to-end encryption uses a key that no request holds.
		scheme: "pushover",
		url: "pushover://:SECRETpushoverTOKEN@SECRETpushoverUSER/?devices=device" +
			"&encryptionkey=5ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7",
		secrets: []string{
			"SECRETpushoverTOKEN", "SECRETpushoverUSER", "5ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7",
		},
		body:    `{"status":1}`,
		refusal: `{"status":0,"errors":["REFUSAL"]}`,
		// Each message is encrypted with a random value.
		randomized: true,
	},
	{
		scheme:  "rocketchat",
		url:     "rocketchat://rocketchat.example.invalid/SECRETrocketTOKENA/SECRETrocketTOKENB",
		secrets: []string{"SECRETrocketTOKENA", "SECRETrocketTOKENB"},
		refusal: `{"success":false,"error":"REFUSAL"}`,
	},
	{
		scheme:  "signal",
		url:     "signal://signal.example.invalid:8080/+15551234567/+15559876543?token=SECRETsignalTOKEN",
		secrets: []string{"SECRETsignalTOKEN"},
		body:    `{"timestamp":1}`,
		refusal: `{"error":"REFUSAL","account":"REFUSAL","challenge_tokens":["REFUSAL"]}`,
	},
	{
		// A username and a password take the place of the token.
		scheme:  "signal",
		url:     "signal://contract:SECRETsignalPASSWORD@signal.example.invalid:8080/+15551234567/+15559876543",
		secrets: []string{"SECRETsignalPASSWORD"},
		body:    `{"timestamp":1}`,
		refusal: `{"error":"REFUSAL","account":"REFUSAL","challenge_tokens":["REFUSAL"]}`,
	},
	{
		scheme:  "signalgrid",
		url:     "signalgrid://SECRETsignalgridKEY@SECRETsignalgridCHANNEL",
		secrets: []string{"SECRETsignalgridKEY", "SECRETsignalgridCHANNEL"},
		body:    `{"text":"OK","code":"200"}`,
		refusal: `{"text":"REFUSAL","code":"REFUSAL"}`,
	},
	{
		scheme:  "slack",
		url:     "slack://AAAAAAAAA/BBBBBBBBB/SECRETslackTOKENxxxxxxxx",
		secrets: []string{"SECRETslackTOKENxxxxxxxx"},
		body:    "ok",
	},
	{
		scheme:  "smtp",
		url:     "smtp://contract:SECRETsmtpPASSWORD@mail.example.invalid:587/?fromAddress=from@example.invalid&toAddresses=to@example.invalid",
		kind:    netTCP,
		secrets: []string{"SECRETsmtpPASSWORD"},
	},
	{
		// OAuth2 with a refresh token makes a token request through the
		// injected HTTP client before it dials the SMTP server.
		scheme: "smtp",
		url: "smtp://contract@mail.example.invalid:587/?fromAddress=from@example.invalid&toAddresses=to@example.invalid" +
			"&auth=OAuth2&clientid=contract-client&clientsecret=SECRETsmtpCLIENTSECRET&refreshtoken=SECRETsmtpREFRESHTOKEN" +
			"&tokenurl=https%3A%2F%2Foauth.example.invalid%2Ftoken",
		kind:    netTCP,
		secrets: []string{"SECRETsmtpCLIENTSECRET", "SECRETsmtpREFRESHTOKEN"},
		body:    `{"access_token":"contract-access-token","token_type":"Bearer","expires_in":3600}`,
		refusal: `{"error":"invalid_request","error_description":"REFUSAL"}`,
	},
	{
		// OAuth2 with the client credentials grant makes a token request
		// through the injected HTTP client before it dials the SMTP server.
		scheme: "smtp",
		url: "smtp://contract@mail.example.invalid:587/?fromAddress=from@example.invalid&toAddresses=to@example.invalid" +
			"&auth=OAuth2&clientid=contract-client&clientsecret=SECRETsmtpCLIENTSECRET" +
			"&scopes=https%3A%2F%2Foauth.example.invalid%2F.default&tokenurl=https%3A%2F%2Foauth.example.invalid%2Ftoken",
		kind:    netTCP,
		secrets: []string{"SECRETsmtpCLIENTSECRET"},
		body:    `{"access_token":"contract-access-token","token_type":"Bearer","expires_in":3600}`,
		refusal: `{"error":"invalid_request","error_description":"REFUSAL"}`,
	},
	{
		scheme: "teams",
		url: "teams://?host=https%3A%2F%2Fdefault0123.environment.api.powerplatform.com%3A443" +
			"%2Fpowerautomate%2Fautomations%2Fdirect%2Fworkflows%2F00000000000000000000000000000000" +
			"%2Ftriggers%2Fmanual%2Fpaths%2Finvoke%3Fapi-version%3D1%26sp%3D%252Ftriggers%252Fmanual%252Frun" +
			"%26sv%3D1.0%26sig%3DSECRETteamsSIG",
		secrets: []string{"SECRETteamsSIG"},
	},
	{
		scheme:    "telegram",
		url:       "telegram://123456789:SECRETtelegramTOKENxxxxxxxxxxxxxxxx@telegram?chats=contract",
		secrets:   []string{"SECRETtelegramTOKENxxxxxxxxxxxxxxxx"},
		body:      `{"ok":true,"result":{"message_id":1}}`,
		serverKey: "apiurl",
		refusal:   `{"ok":false,"error_code":400,"description":"REFUSAL"}`,
	},
	{
		scheme:  "twilio",
		url:     "twilio://ACaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:SECRETtwilioTOKEN@+15551234567/+15559876543",
		secrets: []string{"SECRETtwilioTOKEN"},
		status:  http.StatusCreated,
		body:    `{"sid":"SM123"}`,
		refusal: `{"code":21211,"message":"REFUSAL","status":400}`,
	},
	{
		// Every option is set, so the checks have a value of each to vary.
		scheme:      "watchgoose",
		url:         "watchgoose://SECRETwatchgoosePINGKEY/contract-check?create=yes&rid=123e4567-e89b-12d3-a456-426614174000&state=start&title=Contract",
		secrets:     []string{"SECRETwatchgoosePINGKEY"},
		body:        "OK",
		contentType: "text/plain; charset=utf-8",
	},
	{
		// A check named by its UUID, which is the secret of its ping URL.
		scheme:      "watchgoose",
		url:         "watchgoose://5ec2e7c0-ffee-4bad-8c0d-e5ec2e7c0de5",
		secrets:     []string{"5ec2e7c0-ffee-4bad-8c0d-e5ec2e7c0de5"},
		body:        "OK",
		contentType: "text/plain; charset=utf-8",
	},
	{
		scheme:  "wecom",
		url:     "wecom://SECRETwecomKEY",
		secrets: []string{"SECRETwecomKEY"},
		body:    `{"errcode":0,"errmsg":"ok"}`,
		refusal: `{"errcode":93000,"errmsg":"REFUSAL"}`,
	},
	{
		scheme:  "xmpp",
		url:     "xmpp://contract:SECRETxmppPASSWORD@xmpp.example.invalid/?to=bob@example.invalid&roompassword=SECRETxmppROOM",
		kind:    netTCP,
		secrets: []string{"SECRETxmppPASSWORD", "SECRETxmppROOM"},
	},
	{
		scheme:  "xmpps",
		url:     "xmpps://contract:SECRETxmppsPASSWORD@xmpp.example.invalid/?to=bob@example.invalid&roompassword=SECRETxmppsROOM",
		kind:    netTCP,
		secrets: []string{"SECRETxmppsPASSWORD", "SECRETxmppsROOM"},
	},
	{
		scheme:  "zulip",
		url:     "zulip://bot%40example.invalid:SECRETzulipKEY@zulip.example.invalid/?stream=foo&topic=bar",
		secrets: []string{"SECRETzulipKEY"},
		refusal: `{"result":"error","msg":"REFUSAL","code":"REFUSAL"}`,
	},
}

// allowlist records known contract failures by check and scheme, each tagged with
// its audit finding. Fixing a failure must remove its entry, because
// TestIntegrationContract fails if an allowlisted case passes.
var allowlist = map[string]map[string]knownFailure{
	checkSendBudget: {
		// Zulip's limits lookup is optional, so it is capped below the budget and
		// a slow lookup leaves the message request the rest of the budget.
		"zulip": {"Zulip caps its optional limits lookup at 10s by design", failBudget},
	},
	checkSendKeepsDeadline: {
		// An attempt that gets no answer is given up for another one. A longer
		// deadline allows more attempts.
		"mqtt":  {"MQTT caps each attempt to connect at 30s by design", failDeadlineChanged},
		"mqtts": {"MQTT caps each attempt to connect at 30s by design", failDeadlineChanged},
		// Zulip's limits lookup is optional, so it is capped below the caller's
		// deadline and a slow lookup leaves the message request the rest.
		"zulip": {"Zulip caps its optional limits lookup at 10s by design", failDeadlineChanged},
	},
	checkUnknownParams: {
		// Generic sends every param that is not a config key as a field of the
		// webhook body, and the logger uses its params as template data.
		"generic": {"Generic sends params that are not config keys in the webhook body by design", failUnknownParamAccepted},
		"logger":  {"The logger uses its params as data for its message template by design", failUnknownParamAccepted},
	},
	checkUnknownKeys: {
		"generic": {"Generic sends URL query keys that are not config keys to the webhook by design", failUnknownKeyAccepted},
		"logger":  {"The logger has no settings and ignores its URL by design", failUnknownKeyAccepted},
	},
	checkConfigOnlyService: {
		"matrix": {"Matrix refuses to send until Initialize succeeds, by design", failConfigOnlyDiffers},
	},
}

var (
	errTransport        = errors.New("contract: transport failure")
	errDial             = errors.New("contract: dial blocked")
	errDefaultTransport = errors.New("contract: http.DefaultTransport must not be used")
	errLookupBlocked    = errors.New("contract: DNS lookups are blocked")
	errHoldReleased     = errors.New("contract: held operation released when the test ended")
)

var (
	// defaultTransportHits counts uses of http.DefaultTransport across the package.
	defaultTransportHits atomic.Int64
	// lookupHits counts blocked DNS lookups, which reveal requests made through
	// transports other than http.DefaultTransport.
	lookupHits atomic.Int64
)

var (
	// standardKeyPattern matches the config keys that name a TLS option.
	standardKeyPattern = regexp.MustCompile(`tls|verify|insecure|scheme`)
	// standardKeys are the key names a TLS option may use. Deprecated keys are
	// listed apart from Keys by the format package, so they are not checked.
	standardKeys = []string{"skiptlsverify", "disabletls", "usestarttls", "starttls", "requirestarttls"}
	// wordPattern matches the words that the empty_list_elements check compares
	// requests by.
	//
	// A word is a run of letters and digits, or a run of other characters.
	wordPattern = regexp.MustCompile(`[[:alnum:]]+|[^[:alnum:]]+`)
)

// TestMain blocks every path to the real network for this package. Requests through
// http.DefaultTransport are counted and refused, and DNS lookups fail, so a service
// that bypasses the injected client or dialer is detected and never leaves the host.
// Every test in the package runs under these fakes, so router tests inject their
// HTTP clients and dialers.
func TestMain(m *testing.M) {
	http.DefaultTransport = roundTripperFunc(func(*http.Request) (*http.Response, error) {
		defaultTransportHits.Add(1)

		return nil, errDefaultTransport
	})

	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			lookupHits.Add(1)

			return nil, errLookupBlocked
		},
	}

	// Initialize the net package's lazily created resolver state outside any
	// synctest bubble; a first lookup inside a bubble would bind it to that bubble.
	_, _ = net.DefaultResolver.LookupHost(context.Background(), "contract-warmup.invalid")

	os.Exit(m.Run())
}

// TestIntegrationContract runs each contract check against every registered
// scheme.
//
// Known failures are listed in [allowlist]. They are reported as skips, and an
// allowlisted case that starts passing fails, so each fix must remove its entry.
//
//nolint:paralleltest // Swaps http.DefaultTransport and counts its use per case.
func TestIntegrationContract(t *testing.T) {
	checkFixtureCoverage(t)

	checks := []struct {
		name string
		run  func(t *testing.T, fx *fixture) failure
	}{
		{checkInitializeNoIO, runInitializeNoIO},
		{checkSendUsesInjection, runSendUsesInjection},
		{checkReservedParams, runReservedParams},
		{checkParamsDoNotPersist, runParamsDoNotPersist},
		{checkNilHTTPClient, runNilHTTPClient},
		{checkTypedNilHTTPClient, runTypedNilHTTPClient},
		{checkNilPointerHTTPClient, runNilPointerHTTPClient},
		{checkClientFieldOrder, runClientFieldOrder},
		{checkNoSecretLeaks, runNoSecretLeaks},
		{checkNoSecretLeaksDefault, runNoSecretLeaksDefault},
		{checkNoSecretLeaksMalformed, runNoSecretLeaksMalformed},
		{checkNoSecretLeaksEchoed, runNoSecretLeaksEchoed},
		{checkSendUsesContext, runSendUsesContext},
		{checkStandardKeyNames, runStandardKeyNames},
		{checkKeyDescriptions, runKeyDescriptions},
		{checkURLParts, runURLParts},
		{checkDeprecatedFields, runDeprecatedFields},
		{checkSendBudget, runSendBudget},
		{checkSendKeepsDeadline, runSendKeepsDeadline},
		{checkPlaintextWarning, runPlaintextWarning},
		{checkLeveledLogs, runLeveledLogs},
		{checkConflictingKeys, runConflictingKeys},
		{checkUnknownParams, runUnknownParams},
		{checkUnknownKeys, runUnknownKeys},
		{checkGeneratedURL, runGeneratedURL},
		{checkCheckedConfig, runCheckedConfig},
		{checkSendLikeReadBack, runSendLikeReadBack},
		{checkPathSegments, runPathSegments},
		{checkEmptyListElements, runEmptyListElements},
		{checkRedirectFails, runRedirectFails},
		{checkCutOffReply, runCutOffReply},
		{checkNoOutcomeReply, runNoOutcomeReply},
		{checkCutOffErrorReply, runCutOffErrorReply},
		{checkRefusalNamesStatus, runRefusalNamesStatus},
		{checkRequestBodyReplayable, runRequestBodyReplayable},
		{checkExplicitDefaults, runExplicitDefaults},
		{checkConfigOnlyService, runConfigOnlyService},
		{checkURLReplacesConfig, runURLReplacesConfig},
	}

	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			for _, fx := range fixtures {
				if fx.randomized && slices.Contains(comparingChecks, check.name) {
					continue
				}

				t.Run(fx.scheme, func(t *testing.T) {
					result := check.run(t, fx)
					assertContract(t, check.name, fx.scheme, result)
				})
			}
		})
	}
}

// TestIntegrationIPv6Hosts verifies that every service that connects to its
// URL's host accepts an IPv6 address in brackets, with or without a port,
// keeps the brackets and port in its config URL so the config survives a round
// trip, and rejects an unbracketed IPv6 address, which url.Parse splits at its
// last colon.
func TestIntegrationIPv6Hosts(t *testing.T) {
	t.Parallel()

	for _, scheme := range serverHostSchemes {
		fixtureURL := fixtureFor(t, scheme).url

		for _, host := range []string{"[2001:db8::1]", "[2001:db8::1]:8443"} {
			t.Run(scheme+" "+host, func(t *testing.T) {
				t.Parallel()

				serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
				require.NoError(t, err)

				service, err := serviceRouter.Locate(withURLHost(t, fixtureURL, host))
				closeService(t, service)
				require.NoError(t, err)

				first := format.GetServiceConfig(service).GetURL()
				assert.Equal(t, "2001:db8::1", first.Hostname())
				assert.True(t, strings.HasPrefix(first.Host, "[2001:db8::1]"), "host %q lost its brackets", first.Host)

				if strings.HasSuffix(host, ":8443") {
					assert.Equal(t, "8443", first.Port())
				}

				restored, err := serviceRouter.Locate(first.String())
				closeService(t, restored)
				require.NoError(t, err)
				assert.Equal(t, first.Host, format.GetServiceConfig(restored).GetURL().Host)
			})
		}

		t.Run(scheme+" unbracketed", func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(withURLHost(t, fixtureURL, "2001:db8::1"))
			closeService(t, service)
			require.ErrorIs(t, err, serviceurl.ErrInvalidHost)
		})
	}
}

// TestIntegrationFixedHosts verifies that a service whose provider has fixed
// hosts rejects any other host, and takes its own host in any letter case.
func TestIntegrationFixedHosts(t *testing.T) {
	t.Parallel()

	for _, scheme := range fixedHostSchemes {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			fixtureURL := fixtureFor(t, scheme).url
			parsed, err := url.Parse(fixtureURL)
			require.NoError(t, err)

			for _, host := range []string{"other.example.invalid", parsed.Host + ".example.invalid", parsed.Host + ":8443"} {
				_, err = locateDefault(t, withURLHost(t, fixtureURL, host), log.New(io.Discard, "", 0))
				require.Error(t, err, "host %q was accepted", host)
			}

			service, err := locateDefault(t, withURLHost(t, fixtureURL, strings.ToUpper(parsed.Host)), log.New(io.Discard, "", 0))
			require.NoError(t, err)
			assert.Equal(t, parsed.Host, format.GetServiceConfig(service).GetURL().Host)
		})
	}
}

// TestIntegrationURLPortRange verifies that every service whose URL host is
// the server it connects to rejects a URL port outside 1 to 65535.
//
// Port 0 is reserved and a port is a 16-bit number, so no such URL can reach a
// server. Ports 0 and 65536 must each fail with [serviceurl.ErrInvalidPort],
// and a port inside the range must still read.
func TestIntegrationURLPortRange(t *testing.T) {
	t.Parallel()

	for _, scheme := range serverHostSchemes {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			fixtureURL := fixtureFor(t, scheme).url

			parsed, err := url.Parse(fixtureURL)
			require.NoError(t, err)

			// locate reads the fixture's URL with port as its port.
			locate := func(port string) error {
				_, err := locateDefault(t, withURLHost(t, fixtureURL, parsed.Hostname()+":"+port), log.New(io.Discard, "", 0))

				return err
			}

			require.NoError(t, locate("8443"))

			for _, port := range []string{"0", "65536"} {
				assert.ErrorIs(t, locate(port), serviceurl.ErrInvalidPort, "port %s", port)
			}
		})
	}
}

// TestIntegrationMissingHost verifies how each service treats a URL without a
// host: the services with a documented default host use it, keep it in their
// config URL, and survive a round trip, while the services without one reject
// the URL.
func TestIntegrationMissingHost(t *testing.T) {
	t.Parallel()

	// defaultHosts lists the schemes that apply a default host, with that host.
	defaultHosts := map[string]string{
		"mqtt": "localhost", "mqtts": "localhost", "ntfy": "ntfy.sh", "signal": "localhost",
	}

	for scheme, wantHost := range defaultHosts {
		t.Run(scheme+" default", func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(withURLHost(t, fixtureFor(t, scheme).url, ""))
			closeService(t, service)
			require.NoError(t, err)

			first := format.GetServiceConfig(service).GetURL()
			assert.Equal(t, wantHost, first.Hostname())

			restored, err := serviceRouter.Locate(first.String())
			closeService(t, restored)
			require.NoError(t, err)
			assert.Equal(t, first.Host, format.GetServiceConfig(restored).GetURL().Host)
		})
	}

	// requiredHostSchemes lists the schemes whose URL must name a host.
	requiredHostSchemes := []string{"fluxer", "generic", "gotify", "healthchecks", "mattermost", "notifiarr", "rocketchat", "smtp"}

	for _, scheme := range requiredHostSchemes {
		t.Run(scheme+" rejected", func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(withURLHost(t, fixtureFor(t, scheme).url, ""))
			closeService(t, service)
			require.Error(t, err)
		})
	}
}

// TestIntegrationPlaceholderURL verifies that services read a URL by its
// values and give no particular URL its own handling. Each scheme must give
// the placeholder URL <scheme>://dummy@dummy.com the same result as a URL of
// the same shape with another user and host, and when both are accepted, the
// same config URL with those values swapped.
func TestIntegrationPlaceholderURL(t *testing.T) {
	t.Parallel()

	// swap turns the placeholder's user and host into the other URL's.
	swap := strings.NewReplacer("dummy.com", "dummx.com", "dummy", "dumm1")

	for _, scheme := range router.SupportedSchemas() {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			placeholder, placeholderErr := serviceRouter.Locate(scheme + "://dummy@dummy.com")
			closeService(t, placeholder)

			other, otherErr := serviceRouter.Locate(scheme + "://dumm1@dummx.com")
			closeService(t, other)

			require.Equal(t, otherErr == nil, placeholderErr == nil,
				"placeholder error %v, other URL error %v", placeholderErr, otherErr)

			if placeholderErr == nil {
				// Both URLs are parsed from their strings, so a config URL built
				// with an opaque part compares the same as its parsed form.
				want, err := url.Parse(format.GetServiceConfig(other).GetURL().String())
				require.NoError(t, err)

				got, err := url.Parse(swap.Replace(format.GetServiceConfig(placeholder).GetURL().String()))
				require.NoError(t, err)

				assertSameURL(t, want, got)
			}
		})
	}
}

// TestIntegrationMalformedQuery verifies that every service that reads its URL
// query rejects a query pair with a malformed escape or a literal semicolon,
// which url.URL.Query would drop without an error, including in the webhook URL
// of a custom URL. ntfy reads a literal semicolon as part of the value, which
// keeps its semicolon-separated actions working, so it accepts the semicolon.
func TestIntegrationMalformedQuery(t *testing.T) {
	t.Parallel()

	// queryless lists the schemes that do not read their URL query.
	queryless := []string{"logger", "rocketchat"}

	// semicolonValueSchemes lists the schemes that read a literal semicolon as
	// part of the value.
	semicolonValueSchemes := []string{"ntfy"}

	// pairs lists the malformed query pairs by name.
	pairs := map[string]string{"escape": "title=%zz", "semicolon": "title=a;b"}

	for pairName, pair := range pairs {
		// rawURLs lists the service URLs to test by scheme: each fixture with the
		// pair added to its query, and the custom URLs.
		rawURLs := map[string]string{
			"generic custom":   "generic+https://hooks.example.invalid/webhook?" + pair,
			"notifiarr custom": "notifiarr+https://notifiarr.example.invalid/api?" + pair,
		}

		for _, fx := range fixtures {
			if slices.Contains(queryless, fx.scheme) {
				continue
			}

			serviceURL, err := url.Parse(fx.url)
			require.NoError(t, err)

			if serviceURL.RawQuery != "" {
				serviceURL.RawQuery += "&"
			}

			serviceURL.RawQuery += pair
			rawURLs[fx.scheme] = serviceURL.String()
		}

		for scheme, rawURL := range rawURLs {
			t.Run(scheme+" "+pairName, func(t *testing.T) {
				t.Parallel()

				serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
				require.NoError(t, err)

				service, err := serviceRouter.Locate(rawURL)
				closeService(t, service)

				if pairName == "semicolon" && slices.Contains(semicolonValueSchemes, scheme) {
					require.NoError(t, err)

					return
				}

				require.ErrorIs(t, err, serviceurl.ErrInvalidQuery)
			})
		}
	}
}

// TestIntegrationEmptyFragment verifies that every scheme, and the custom
// URLs, reject a service URL that ends in a bare "#". A parsed URL cannot tell
// it from a URL without one, so the router rejects it before the service sees
// the URL.
func TestIntegrationEmptyFragment(t *testing.T) {
	t.Parallel()

	// rawURLs lists the service URLs to test by scheme: each fixture and the
	// custom URLs, all with a bare "#" appended.
	rawURLs := map[string]string{
		"generic custom":   "generic+https://hooks.example.invalid/webhook#",
		"notifiarr custom": "notifiarr+https://notifiarr.example.invalid/api#",
	}

	for _, fx := range fixtures {
		require.NotContains(t, fx.url, "#", "the fixture URL must have no fragment of its own")

		rawURLs[fx.scheme] = fx.url + "#"
	}

	for scheme, rawURL := range rawURLs {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(rawURL)
			closeService(t, service)

			require.ErrorIs(t, err, router.ErrEmptyFragment)
		})
	}
}

// TestIntegrationResponsesReadToEnd verifies that every HTTP service reads
// each reply to its end before it closes it, for a success and an error
// status. A reply closed early leaves the transport to read the rest in the
// background, and a request sent right after it can then need a new
// connection.
func TestIntegrationResponsesReadToEnd(t *testing.T) {
	t.Parallel()

	for _, fx := range fixtures {
		if fx.kind != netHTTP {
			continue
		}

		for _, status := range []int{cmp.Or(fx.status, http.StatusOK), http.StatusInternalServerError} {
			t.Run(fmt.Sprintf("%s %d", fx.scheme, status), func(t *testing.T) {
				t.Parallel()

				var (
					mu     sync.Mutex
					bodies []*endTrackedBody
				)

				answered := *fx
				answered.status = status
				answer := respond(&answered, false)

				client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
					res, err := answer(req)
					if err != nil {
						return nil, err
					}

					content, err := io.ReadAll(res.Body)
					if err != nil {
						return nil, err
					}

					body := &endTrackedBody{r: bytes.NewReader(content)}
					res.Body = body
					res.ContentLength = int64(len(content))

					mu.Lock()

					bodies = append(bodies, body)

					mu.Unlock()

					return res, nil
				})

				// Services that retry an error status wait between attempts, so the
				// send runs on synctest's fake clock.
				synctest.Test(t, func(t *testing.T) {
					serviceRouter, err := router.NewWithOptions(
						log.New(io.Discard, "", 0),
						types.SenderOptions{HTTPClient: client},
					)
					require.NoError(t, err)

					service, err := serviceRouter.Locate(fx.url)
					require.NoError(t, err)

					defer closeService(t, service)

					_ = service.Send("contract message", nil)
				})

				mu.Lock()
				defer mu.Unlock()

				require.NotEmpty(t, bodies, "the service made no request")

				for i, body := range bodies {
					assert.True(t, body.closed.Load(), "response %d was not closed", i)
					assert.True(t, body.drainedAtClose.Load(), "response %d was closed before it was read to its end", i)
				}
			})
		}
	}
}

// TestIntegrationResponseBodyLimit verifies that no HTTP service reads more of
// a response body than [httpbody.MaxSize] plus the one byte that detects an
// oversized body. Every response carries the fixture's body followed by spaces
// up to [oversizedBodySize]. The check runs with the fixture's status and with
// an error status, because some services read the body only on an error. A
// send that gets the error status must still fail. One that gets the success
// status must succeed, because the provider has accepted the message. The
// services that cannot tell that without the whole reply must fail, and so must
// Matrix, whose first reply answers its join and not the message.
func TestIntegrationResponseBodyLimit(t *testing.T) {
	t.Parallel()

	for _, fx := range fixtures {
		if fx.kind != netHTTP {
			continue
		}

		for _, status := range []int{cmp.Or(fx.status, http.StatusOK), http.StatusInternalServerError} {
			t.Run(fmt.Sprintf("%s %d", fx.scheme, status), func(t *testing.T) {
				t.Parallel()

				var (
					mu      sync.Mutex
					counts  []*atomic.Int64
					sendErr error
				)

				answered := *fx
				answered.status = status
				answer := respond(&answered, false)

				client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
					res, err := answer(req)
					if err != nil {
						return nil, err
					}

					read := &atomic.Int64{}

					mu.Lock()

					counts = append(counts, read)

					mu.Unlock()

					content := io.MultiReader(res.Body, io.LimitReader(spaceReader{}, oversizedBodySize))
					res.Body = io.NopCloser(&countedBody{r: content, read: read})

					return res, nil
				})

				// Services that retry an error status wait between attempts, so the
				// send runs on synctest's fake clock.
				synctest.Test(t, func(t *testing.T) {
					serviceRouter, err := router.NewWithOptions(
						log.New(io.Discard, "", 0),
						types.SenderOptions{HTTPClient: client},
					)
					require.NoError(t, err)

					service, err := serviceRouter.Locate(fx.url)
					require.NoError(t, err)

					defer closeService(t, service)

					sendErr = service.Send("contract message", nil)
				})

				// A capped read must not turn a failed request into a success.
				switch {
				case status >= http.StatusBadRequest:
					require.Error(t, sendErr, "the send succeeded despite status %d", status)
				case slices.Contains(wholeReplyNeeded, fx.scheme):
					require.Error(t, sendErr, "the send succeeded without a reply it can use")
				default:
					require.NoError(t, sendErr, "the send failed because of its oversized reply")
				}

				mu.Lock()
				defer mu.Unlock()

				require.NotEmpty(t, counts, "the service made no request")

				for i, read := range counts {
					assert.LessOrEqual(t, read.Load(), int64(httpbody.MaxSize)+1, "response %d", i)
				}
			})
		}
	}
}

// TestIntegrationMaskedConfig verifies that rendering a service's config with
// [format.ConsoleTreeRenderer.MaskSensitive], as the CLI's verify command does,
// shows none of the fixture's secrets, and that each secret is still shown
// without masking. A secret that survives masking is held by a field without a
// `sensitive:"true"` tag. The fixture must list the value of each field that has the
// tag, because the leak checks look only for the secrets it lists.
func TestIntegrationMaskedConfig(t *testing.T) {
	t.Parallel()

	for _, fx := range fixtures {
		t.Run(fx.scheme, func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(fx.url)
			require.NoError(t, err)
			closeService(t, service)

			config := format.GetServiceConfig(service)
			node := format.GetConfigFormat(config)
			masked := format.ConsoleTreeRenderer{WithValues: true, MaskSensitive: true}.RenderTree(node, "")
			plain := format.ConsoleTreeRenderer{WithValues: true, MaskSensitive: false}.RenderTree(node, "")

			for _, secret := range fx.secrets {
				assert.NotContains(t, masked, secret, "the masked config shows a secret")

				// Secrets held outside the config tree, such as generic's custom
				// headers, never appear in it.
				if fx.scheme != "generic" {
					assert.Contains(t, plain, secret, "the unmasked config hides a secret")
				}
			}

			for _, field := range sensitiveFields(t, config) {
				listed := func(secret string) bool { return strings.Contains(field.Value, secret) }
				assert.True(t, field.Value == "" || slices.ContainsFunc(fx.secrets, listed), "the fixture lists no secret for %s", field.Name)
			}
		})
	}
}

// TestIntegrationSensitiveFieldsCovered verifies that a fixture of each scheme sets
// each config field with a `sensitive:"true"` tag. The leak checks see only the
// credentials that a fixture holds.
func TestIntegrationSensitiveFieldsCovered(t *testing.T) {
	t.Parallel()

	covered := map[string]bool{}

	for _, fx := range fixtures {
		config, result := fixtureConfig(t, fx.url)
		require.Equal(t, failNone, result.kind, result.detail)

		for _, field := range sensitiveFields(t, config) {
			name := fx.scheme + " " + field.Name
			covered[name] = covered[name] || field.Value != ""
		}
	}

	for name, set := range covered {
		assert.True(t, set, "no fixture sets %s", name)
	}
}

// TestIntegrationMaskedURL verifies that [format.MaskedURL], which the CLI uses
// to print URLs, holds none of a fixture's secrets while the unmasked config
// URL holds each of them, and that the masked URL parses with the scheme of
// the config URL.
func TestIntegrationMaskedURL(t *testing.T) {
	t.Parallel()

	for _, fx := range fixtures {
		if len(fx.secrets) == 0 {
			continue
		}

		t.Run(fx.scheme, func(t *testing.T) {
			t.Parallel()

			serviceRouter, err := router.NewWithOptions(log.New(io.Discard, "", 0), types.SenderOptions{})
			require.NoError(t, err)

			service, err := serviceRouter.Locate(fx.url)
			require.NoError(t, err)
			closeService(t, service)

			config := format.GetServiceConfig(service)
			masked := format.MaskedURL(config).String()
			plainURL := config.GetURL()
			plain := plainURL.String()

			for _, secret := range fx.secrets {
				assert.NotContains(t, masked, secret, "the masked URL holds a secret")
				assert.Contains(t, plain, url.QueryEscape(secret), "the config URL drops a secret")
			}

			parsed, err := url.Parse(masked)
			require.NoError(t, err)
			assert.Equal(t, plainURL.Scheme, parsed.Scheme)
		})
	}
}

// TestIntegrationItemTimeout verifies that a target that does not answer
// fails when its share of the send's time runs out, that the next target is
// still sent, and that the router reports that target's error as the service
// did, not as a timeout of the whole send.
func TestIntegrationItemTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var chats []string

		client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)

			if strings.Contains(string(body), `"chat_id":"hung"`) {
				chats = append(chats, "hung")

				<-req.Context().Done()

				return nil, req.Context().Err()
			}

			chats = append(chats, "next")

			return respond(fixtureFor(t, "telegram"), false)(req)
		})

		serviceRouter, err := router.NewWithOptions(nil, types.SenderOptions{HTTPClient: client},
			"telegram://12345:SECRETtoken@telegram/?chats=hung,next")
		require.NoError(t, err)

		errs := serviceRouter.Send("message", nil)

		require.Len(t, errs, 1)
		require.NotErrorIs(t, errs[0], router.ErrServiceTimeout)
		require.ErrorIs(t, errs[0], context.DeadlineExceeded)
		assert.Contains(t, errs[0].Error(), `sending to chat "hung"`)
		assert.Equal(t, []string{"hung", "next"}, chats)
	})
}

// TestIntegrationServiceLogger verifies that the leveled records of the
// router and its services carry the service's ID. The logger reaches the
// services through the router's constructor or through SetLogger. It is a
// plain logger or a slog logger. The generic service logs the plaintext
// warning for an http custom URL, and the response status at Debug.
func TestIntegrationServiceLogger(t *testing.T) {
	t.Parallel()

	const customURL = "generic+http://example.invalid/hook"

	ok := httpClientFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{Status: "200 OK", StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
	})
	opts := types.SenderOptions{HTTPClient: ok}

	t.Run("plain logger", func(t *testing.T) {
		t.Parallel()

		logs := &syncBuffer{}

		serviceRouter, err := router.NewWithOptions(log.New(logs, "", 0), opts, customURL)
		require.NoError(t, err)

		for _, err := range serviceRouter.Send("message", nil) {
			require.NoError(t, err)
		}

		assert.Equal(t,
			"DEBUG got custom URL service=generic\n"+
				"DEBUG converted custom URL service=generic\n"+
				"WARN sending without TLS service=generic\n"+
				`DEBUG response received service=generic status="200 OK"`+"\n",
			logs.String())
	})

	t.Run("slog logger", func(t *testing.T) {
		t.Parallel()

		logs := &syncBuffer{}
		logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{
			AddSource: false,
			Level:     slog.LevelDebug,
			ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
				if len(groups) == 0 && attr.Key == slog.TimeKey {
					return slog.Attr{}
				}

				return attr
			},
		}))

		serviceRouter, err := router.NewWithOptions(types.NewSlogLogger(logger), opts, customURL)
		require.NoError(t, err)

		for _, err := range serviceRouter.Send("message", nil) {
			require.NoError(t, err)
		}

		assert.Equal(t,
			`level=DEBUG msg="got custom URL" service=generic`+"\n"+
				`level=DEBUG msg="converted custom URL" service=generic`+"\n"+
				`level=WARN msg="sending without TLS" service=generic`+"\n"+
				`level=DEBUG msg="response received" service=generic status="200 OK"`+"\n",
			logs.String())
	})

	t.Run("warning source", func(t *testing.T) {
		t.Parallel()

		logs := &syncBuffer{}
		logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{AddSource: true, Level: slog.LevelWarn}))

		serviceRouter, err := router.NewWithOptions(types.NewSlogLogger(logger), opts, customURL)
		require.NoError(t, err)

		for _, err := range serviceRouter.Send("message", nil) {
			require.NoError(t, err)
		}

		// The source is the service's call to the shared warning, not the
		// library's logging code.
		assert.Regexp(t, `level=WARN source=\S+/specialized/generic/generic\.go:\d+ msg="sending without TLS"`, logs.String())
	})

	t.Run("set logger", func(t *testing.T) {
		t.Parallel()

		logs := &syncBuffer{}

		serviceRouter, err := router.NewWithOptions(nil, opts, customURL)
		require.NoError(t, err)

		serviceRouter.SetLogger(log.New(logs, "", 0))

		for _, err := range serviceRouter.Send("message", nil) {
			require.NoError(t, err)
		}

		assert.Equal(t,
			"WARN sending without TLS service=generic\n"+`DEBUG response received service=generic status="200 OK"`+"\n",
			logs.String())
	})
}

// TestIntegrationSkipTLSVerify verifies how each HTTP service that lets users
// skip TLS certificate verification treats a server whose certificate cannot
// be verified. [skipVerifyFixtures] picks the services by their skiptlsverify
// key, so a service that adds the key is checked without an edit here.
//
//   - Without skiptlsverify, no request reaches the server.
//   - With skiptlsverify in the URL or in the send params, requests reach it.
//   - The shared warning is logged once for the insecure default client, and
//     never when the caller injected a client.
//
// Known failures are listed in [allowlist], as in [TestIntegrationContract].
func TestIntegrationSkipTLSVerify(t *testing.T) {
	t.Parallel()

	var warning string

	(&logging.Once{}).Insecure(t.Context(), logFunc(func(msg string) { warning = msg }))
	require.NotEmpty(t, warning)

	for _, fx := range skipVerifyFixtures(t) {
		t.Run(fx.scheme, func(t *testing.T) {
			t.Parallel()

			var hits atomic.Int32

			answer := respond(fx, false)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				hits.Add(1)

				resp, _ := answer(req)
				defer resp.Body.Close()

				w.WriteHeader(resp.StatusCode)
				_, _ = io.Copy(w, resp.Body)
			}))
			t.Cleanup(server.Close)

			tlsURLs := skipVerifyURLs{
				base: withURLHost(t, fx.url, server.Listener.Addr().String()),
			}

			// A service that does not send to its URL host names its server in
			// a query key instead.
			if fx.serverKey != "" {
				tlsURLs.base = withURLQuery(t, fx.url, fx.serverKey, server.URL)
			}

			tlsURLs.skip = withURLQuery(t, tlsURLs.base, "skiptlsverify", "yes")

			checks := []struct {
				name string
				run  func(t *testing.T, fx *fixture, urls skipVerifyURLs, hits *atomic.Int32, warning string) failure
			}{
				{checkSkipTLSVerifyURL, runSkipTLSVerifyURL},
				{checkSkipTLSVerifyParams, runSkipTLSVerifyParams},
				{checkInsecureWarning, runInsecureWarning},
				{checkSkipTLSVerifyDeprecated, runSkipTLSVerifyDeprecated},
			}

			for _, check := range checks {
				t.Run(check.name, func(t *testing.T) {
					hits.Store(0)
					assertContract(t, check.name, fx.scheme, check.run(t, fx, tlsURLs, &hits, warning))
				})
			}
		})
	}
}

// skipVerifyFixtures returns the first contract fixture of each scheme whose
// config has a skiptlsverify key and whose service sends over HTTP. XMPP,
// SMTP, and MQTT implement types.DialContextSetter because they dial their own
// TLS connections. Their packages test skipping verification.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []*fixture: the fixtures, in the order of [fixtures].
func skipVerifyFixtures(t *testing.T) []*fixture {
	t.Helper()

	var selected []*fixture

	seen := map[string]bool{}

	for _, fx := range fixtures {
		if seen[fx.scheme] {
			continue
		}

		seen[fx.scheme] = true

		service, err := locateDefault(t, fx.url, log.New(io.Discard, "", 0))
		require.NoError(t, err, fx.scheme)

		if _, dials := service.(types.DialContextSetter); dials {
			continue
		}

		if hasKey(format.GetServiceConfig(service), "skiptlsverify") {
			selected = append(selected, fx)
		}
	}

	return selected
}

// fixtureFor returns the first contract fixture for scheme.
//
// Parameters:
//   - t: the test.
//   - scheme: the service scheme.
//
// Returns:
//   - *fixture: the fixture.
func fixtureFor(t *testing.T, scheme string) *fixture {
	t.Helper()

	for _, fx := range fixtures {
		if fx.scheme == scheme {
			return fx
		}
	}

	t.Fatalf("no fixture for scheme %q", scheme)

	return nil
}

// withURLQuery returns rawURL with the query parameter key set to value.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//   - key: the query parameter.
//   - value: its value.
//
// Returns:
//   - string: the service URL with the parameter set.
func withURLQuery(t *testing.T, rawURL, key, value string) string {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	query := serviceURL.Query()
	query.Set(key, value)
	serviceURL.RawQuery = query.Encode()

	return serviceURL.String()
}

// withURLHost returns rawURL with its host and port replaced by host.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//   - host: the new URL authority, such as [2001:db8::1]:8443.
//
// Returns:
//   - string: the service URL with the new host.
func withURLHost(t *testing.T, rawURL, host string) string {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	serviceURL.Host = host

	return serviceURL.String()
}

// checkFixtureCoverage fails when a registered scheme has no fixture, so new
// services are covered by the contract from the start.
func checkFixtureCoverage(t *testing.T) {
	t.Helper()

	covered := make(map[string]bool, len(fixtures))
	for _, fx := range fixtures {
		covered[fx.scheme] = true
	}

	for _, scheme := range router.SupportedSchemas() {
		if !covered[scheme] {
			t.Errorf("scheme %q has no contract fixture; add one to fixtures", scheme)
		}
	}
}

// assertContract reports a check result, honoring the allowlist. A known failure
// is skipped only when it fails for its declared kind; any other failure is reported.
func assertContract(t *testing.T, check, scheme string, result failure) {
	t.Helper()

	known, isKnown := allowlist[check][scheme]

	switch {
	case result.kind != failNone && isKnown && result.kind == known.kind:
		t.Skipf("known failure (%s): %s", known.finding, result.detail)
	case result.kind != failNone && isKnown:
		t.Errorf("failed for an unexpected reason (allowlisted for %s): %s", known.finding, result.detail)
	case result.kind != failNone:
		t.Error(result.detail)
	case isKnown:
		t.Errorf("%s now passes for %q; remove its allowlist entry (%s)", check, scheme, known.finding)
	}
}

// fail builds a failure with a formatted detail message.
func fail(kind failureKind, msg string, args ...any) failure {
	return failure{kind: kind, detail: fmt.Sprintf(msg, args...)}
}

// runInitializeNoIO verifies that building a service performs no network I/O.
func runInitializeNoIO(t *testing.T, fx *fixture) failure {
	t.Helper()

	var (
		env           *env
		defaultBefore int64
		lookupBefore  int64
		initErr       error
	)

	// Count I/O only after synctest.Test returns, when every goroutine started
	// during Initialize has exited.
	synctest.Test(t, func(t *testing.T) {
		env = newEnv(t, fx, false)
		defaultBefore, lookupBefore = defaultTransportHits.Load(), lookupHits.Load()

		_, initErr = env.locate(t)
	})

	hits := int64(env.ioCount()) +
		defaultTransportHits.Load() - defaultBefore +
		lookupHits.Load() - lookupBefore
	if hits > 0 {
		return fail(failInitIO, "performed %d network operation(s) during Initialize", hits)
	}

	if initErr != nil {
		t.Fatalf("fixture %q failed to initialize: %v", fx.url, initErr)
	}

	return failure{}
}

// runSendUsesInjection verifies that Send goes through the injected client or dialer.
func runSendUsesInjection(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		httpBefore, dialBefore := env.httpCalls(), env.dials.Load()
		before := defaultTransportHits.Load()

		if result = env.send(service, nil); result.kind != failNone {
			return
		}

		httpUsed := env.httpCalls() > httpBefore
		dialUsed := env.dials.Load() > dialBefore
		defaultUsed := defaultTransportHits.Load() > before

		switch {
		case fx.kind == netNone && (httpUsed || dialUsed || defaultUsed):
			result = fail(failUnexpectedIO, "Send performed network I/O for a service without network access")
		case fx.kind == netNone:
		case defaultUsed:
			result = fail(failDefaultTransport, "Send used http.DefaultTransport instead of the injected client")
		case fx.kind == netTCP && !dialUsed, fx.kind == netHTTP && !httpUsed:
			result = fail(failNotInjected, "Send did not use the injected client or dialer")
		}
	})

	return result
}

// runSendUsesContext verifies that the context passed to the router's SendContext
// reaches every request and dial the service makes, and that canceling it ends
// them. Marked requests and dials wait until their context ends, and the caller
// cancels while they wait.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failContextDropped, failCancelIgnored, failNotInjected, or failInit
//     failure, or the zero value.
func runSendUsesContext(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind == netNone {
		return failure{}
	}

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)
		env.holdMarked = true

		serviceRouter, err := router.NewWithOptions(
			env.logger,
			types.SenderOptions{HTTPClient: env.client, DialContext: env.dial},
			fx.url,
		)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		t.Cleanup(func() { _ = serviceRouter.Close() })

		ctx, cancel := context.WithCancel(context.WithValue(t.Context(), contextMarker{}, fx.scheme))
		defer cancel()

		time.AfterFunc(cancelAfter, cancel)

		_ = serviceRouter.SendContext(ctx, "contract message", nil)

		// The router returns when the caller cancels, so wait for the send itself to finish.
		synctest.Wait()

		requests, marked := 0, 0

		for i := range env.client.Calls {
			req, ok := env.client.Calls[i].Arguments.Get(0).(*http.Request)
			if !ok {
				continue
			}

			requests++

			if req.Context().Value(contextMarker{}) == fx.scheme {
				marked++
			}
		}

		dials, markedDials := int(env.dials.Load()), int(env.markedDials.Load())
		canceled := int(env.canceledOps.Load())

		switch {
		case requests+dials == 0:
			result = fail(failNotInjected, "SendContext did not use the injected client or dialer")
		case marked < requests || markedDials < dials:
			result = fail(
				failContextDropped,
				"%d of %d request(s) and %d of %d dial(s) carried the caller's context",
				marked, requests, markedDials, dials,
			)
		case canceled < marked+markedDials:
			result = fail(
				failCancelIgnored,
				"%d of %d request(s) and dial(s) ended when the caller canceled",
				canceled, marked+markedDials,
			)
		}
	})

	return result
}

// runReservedParams verifies that the reserved params never fail a send, whether
// as unknown config keys or for their values. An HTTP service or one without
// network access must succeed. A TCP service must reach the blocked dial, which
// shows that it accepted the params.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failRejectedParams, failInit or failPanic failure, or the zero
//     value.
func runReservedParams(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		params := types.Params{}
		params.SetTitle("contract title")
		params.SetMessage("contract message")
		params.SetLevel(types.Warning)
		params.SetTimestamp(time.Unix(1700000000, 0))

		if result = env.send(service, &params); result.kind != failNone {
			return
		}

		accepted := env.sendErr == nil
		if fx.kind == netTCP {
			accepted = errors.Is(env.sendErr, errDial)
		}

		if !accepted {
			result = fail(failRejectedParams, "a send with the reserved params failed: %v", env.sendErr)
		}
	})

	return result
}

// runUnknownParams verifies that a send with a param that is neither a config
// key nor reserved fails as an unknown config key, so a misspelled param is
// reported instead of ignored.
func runUnknownParams(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		params := types.Params{"contract_unknown": "value"}

		if result = env.send(service, &params); result.kind != failNone {
			return
		}

		if !errors.Is(env.sendErr, format.ErrInvalidConfigKey) &&
			(env.sendErr == nil || !strings.Contains(env.sendErr.Error(), format.ErrInvalidConfigKey.Error())) {
			result = fail(failUnknownParamAccepted, "an unknown param did not fail the send: %v", env.sendErr)
		}
	})

	return result
}

// runUnknownKeys verifies that a URL with a query key that is not a config key
// fails to initialize with [format.ErrInvalidConfigKey], so a misspelled option
// is reported instead of ignored.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failUnknownKeyAccepted failure, or the zero value.
func runUnknownKeys(t *testing.T, fx *fixture) failure {
	t.Helper()

	rawURL := withURLQuery(t, fx.url, "contract_unknown", "value")

	if _, err := locateDefault(t, rawURL, log.New(io.Discard, "", 0)); !errors.Is(err, format.ErrInvalidConfigKey) {
		return fail(failUnknownKeyAccepted, "a URL with an unknown query key was not rejected as one: %v", err)
	}

	return failure{}
}

// runGeneratedURL verifies that the basic generator builds the fixture's URL
// when it is given each setting that the URL holds and no other input. A
// required setting that it cannot ask for, or that no answer fits, fails.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failInit or failGeneratedURLDiffers failure, or the zero value.
func runGeneratedURL(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	configValue := reflect.Indirect(reflect.ValueOf(config))
	props := map[string]string{}

	for _, item := range format.GetConfigFormat(config).Items {
		field := item.Field()

		value, err := format.GetConfigFieldString(configValue, field)
		if err != nil {
			return fail(failGeneratedURLDiffers, "the field %s cannot be written as text: %v", field.Name, err)
		}

		if value != "" {
			props[field.Name] = value
		}
	}

	if _, ok := config.(types.WebhookConfig); ok {
		_, rest, _ := strings.Cut(fx.url, "://")
		props["WebhookURL"] = "https://" + rest
	}

	service, err := new(router.ServiceRouter).NewService(fx.scheme)
	require.NoError(t, err)

	generated, err := (&basic.Generator{Input: strings.NewReader(""), Output: io.Discard}).Generate(service, props, nil)
	if err != nil {
		return fail(failGeneratedURLDiffers, "the generator failed: %v", err)
	}

	if got, want := generated.GetURL().String(), config.GetURL().String(); got != want {
		return fail(failGeneratedURLDiffers, "generated %s instead of %s", got, want)
	}

	return failure{}
}

// runRedirectFails verifies that an HTTP service fails a send whose requests
// are answered with 307 Temporary Redirect and the fixture's success body, with
// an error that names the status. The injected client returns the redirect
// without following it.
func runRedirectFails(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	redirected := *fx
	redirected.status = http.StatusTemporaryRedirect

	result, sendErr := sendAnswered(t, &redirected, respond(&redirected, false))

	switch {
	case result.kind != failNone:
		return result
	case sendErr == nil:
		return fail(failRedirectAccepted, "a send answered with status %d succeeded", redirected.status)
	case !strings.Contains(sendErr.Error(), strconv.Itoa(redirected.status)):
		return fail(failRedirectUnreported, "the error does not name status %d: %v", redirected.status, sendErr)
	default:
		return failure{}
	}
}

// runCutOffReply verifies that an HTTP service counts a message as sent when
// the reply has the fixture's success status and a body of unknown length that
// cannot be read. The provider has the message by then. An error would make a
// caller that retries send it twice. A service in [replyNeeded] must fail
// instead.
func runCutOffReply(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	result, sendErr := sendAnswered(t, fx, cutOffReplies(fx, "", new(atomic.Int64)))
	needed := slices.Contains(replyNeeded, fx.scheme)

	switch {
	case result.kind != failNone:
		return result
	case needed && sendErr == nil:
		return fail(failCutOffReplyAccepted, "a send whose reply could not be read succeeded")
	case !needed && sendErr != nil:
		return fail(failCutOffReplyFailed, "a send whose success reply could not be read failed: %v", sendErr)
	default:
		return failure{}
	}
}

// runNoOutcomeReply verifies that a service in [replyNeeded] fails a send whose
// requests are answered with the fixture's success status and a JSON object that
// has none of the provider's fields. Such a reply can come from an intermediate
// server and does not show that the provider took the message.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failNoOutcomeAccepted, failInit or failPanic failure, or the
//     zero value.
func runNoOutcomeReply(t *testing.T, fx *fixture) failure {
	t.Helper()

	if !slices.Contains(replyNeeded, fx.scheme) {
		return failure{}
	}

	undecided := *fx
	undecided.body = `{"login":"required"}`

	result, sendErr := sendAnswered(t, &undecided, respond(&undecided, false))

	switch {
	case result.kind != failNone:
		return result
	case sendErr == nil:
		return fail(failNoOutcomeAccepted, "a send whose reply gave no outcome succeeded")
	default:
		return failure{}
	}
}

// runCutOffErrorReply verifies that an HTTP service fails a send whose requests
// are answered with an error status and a body that cannot be read, with an
// error that names the status. The read error alone would not tell the user what
// the provider answered. A 400 is final, while a service may retry a 429 or a
// 500 until its attempts run out.
//
// Each status comes with a body that breaks off inside the error reply and with
// one that breaks off after it.
//
// The error must also match the read error when the service read the body. A
// caller could otherwise not tell that the send's deadline ended during the read.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failErrorReplyAccepted, failErrorReplyUnreported,
//     failErrorReplyCauseLost, failInit or failPanic failure, or the zero
//     value.
func runCutOffErrorReply(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	// A service can decode a whole error reply before the read fails.
	starts := []string{"{", cmp.Or(fx.refusal, "{}")}

	for _, status := range []int{http.StatusBadRequest, http.StatusTooManyRequests, http.StatusInternalServerError} {
		for _, start := range starts {
			refused := *fx
			refused.status = status

			// A byte read tells that the service read the body.
			var read atomic.Int64

			result, sendErr := sendAnswered(t, &refused, cutOffReplies(&refused, start, &read))

			switch {
			case result.kind != failNone:
				return result
			case sendErr == nil:
				return fail(failErrorReplyAccepted, "a send answered with status %d and an unreadable body succeeded", status)
			case !strings.Contains(sendErr.Error(), strconv.Itoa(status)):
				return fail(failErrorReplyUnreported, "the error does not name status %d: %v", status, sendErr)
			case read.Load() > 0 && !errors.Is(sendErr, io.ErrUnexpectedEOF):
				return fail(failErrorReplyCauseLost, "the error for status %d does not match the read error after %q: %v", status, start, sendErr)
			default:
			}
		}
	}

	return failure{}
}

// runRefusalNamesStatus verifies that an HTTP service names the status when an
// error reply can be read. The provider's words alone would not tell a user, or a
// program that sorts failures, whether to retry or to fix the credentials. The
// status is a 422, whose digits are in no fixture's error reply.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failRefusalAccepted, failRefusalUnreported, failInit or failPanic
//     failure, or the zero value.
func runRefusalNamesStatus(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP || fx.refusal == "" {
		return failure{}
	}

	refused := *fx
	refused.status = http.StatusUnprocessableEntity
	refused.body = fx.refusal

	result, sendErr := sendAnswered(t, &refused, respond(&refused, false))

	switch {
	case result.kind != failNone:
		return result
	case sendErr == nil:
		return fail(failRefusalAccepted, "a send answered with status %d and an error reply succeeded", refused.status)
	case !strings.Contains(sendErr.Error(), strconv.Itoa(refused.status)):
		return fail(failRefusalUnreported, "the error does not name status %d: %v", refused.status, sendErr)
	default:
		return failure{}
	}
}

// sendAnswered sends a message through the fixture's service, whose requests are
// all answered by the given client. It runs on synctest's fake clock, since a
// service that retries waits between attempts.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture of an HTTP service.
//   - client: the client that answers.
//
// Returns:
//   - failure: a failure that kept the check from running, or the zero value.
//   - error: the send's error.
func sendAnswered(t *testing.T, fx *fixture, client httpClientFunc) (failure, error) {
	t.Helper()

	var (
		result  failure
		sendErr error
	)

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locateWith(t, types.SenderOptions{HTTPClient: client, DialContext: env.dial})
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		result = env.send(service, nil)
		sendErr = env.sendErr
	})

	return result, sendErr
}

// cutOffReplies returns a client that answers every request with the fixture's
// status and a body of unknown length that breaks off.
//
// Parameters:
//   - fx: the fixture whose status the replies have.
//   - start: what each body holds before it breaks off.
//   - read: receives the number of bytes read from the bodies.
//
// Returns:
//   - httpClientFunc: the client.
func cutOffReplies(fx *fixture, start string, read *atomic.Int64) httpClientFunc {
	answer := respond(fx, false)

	return func(req *http.Request) (*http.Response, error) {
		res, err := answer(req)
		if err == nil {
			content := io.MultiReader(strings.NewReader(start), iotest.ErrReader(io.ErrUnexpectedEOF))
			res.Body = io.NopCloser(&countedBody{r: content, read: read})
			res.ContentLength = -1
		}

		return res, err
	}
}

// runRequestBodyReplayable verifies that every request an HTTP service sends
// with a body declares the body's length and can give the same body again
// through GetBody. The holder's default clients follow a same-host 307 or 308
// by sending the body again, and a service that retries a prepared request
// does the same, so a body without a length or a GetBody goes out chunked and
// cannot be sent twice.
func runRequestBodyReplayable(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	var (
		result failure
		mu     sync.Mutex
	)

	answer := respond(fx, false)

	// inspect checks one request's body before the fixture's answer drains it.
	inspect := func(req *http.Request) (*http.Response, error) {
		if req.Body == nil || req.Body == http.NoBody {
			return answer(req)
		}

		body, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(body))

		mu.Lock()
		defer mu.Unlock()

		switch {
		case result.kind != failNone:
		case err != nil:
			result = fail(failBodyNotReplayable, "reading the request body failed: %v", err)
		case req.ContentLength != int64(len(body)):
			result = fail(failBodyUnsized, "a %d-byte request body declared length %d", len(body), req.ContentLength)
		default:
			result = checkGetBody(req, body)
		}

		return answer(req)
	}

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locateWith(t, types.SenderOptions{HTTPClient: httpClientFunc(inspect), DialContext: env.dial})
		if err != nil {
			mu.Lock()
			result = fail(failInit, "initialization failed: %v", err)
			mu.Unlock()

			return
		}

		if sent := env.send(service, nil); sent.kind != failNone {
			mu.Lock()
			result = sent
			mu.Unlock()
		}
	})

	return result
}

// checkGetBody reports whether a request's GetBody gives the body the request
// sent.
//
// Parameters:
//   - req: the request.
//   - body: the body the request sent.
//
// Returns:
//   - failure: a failBodyNotReplayable failure, or the zero value.
func checkGetBody(req *http.Request, body []byte) failure {
	if req.GetBody == nil {
		return fail(failBodyNotReplayable, "the request has no GetBody to send its body again")
	}

	replay, err := req.GetBody()
	if err != nil {
		return fail(failBodyNotReplayable, "GetBody failed: %v", err)
	}

	again, err := io.ReadAll(replay)
	_ = replay.Close()

	switch {
	case err != nil:
		return fail(failBodyNotReplayable, "reading the body from GetBody failed: %v", err)
	case !bytes.Equal(again, body):
		return fail(failBodyNotReplayable, "GetBody gave %d bytes where the request sent %d", len(again), len(body))
	default:
		return failure{}
	}
}

// runExplicitDefaults verifies that a config key a URL sets to its default
// keeps counting as set once the config's URL is read back.
//
// Several services map the level param onto a key, such as a priority, only
// when the URL left that key at its default. A URL that names the default
// turns the mapping off, and the URL its config writes must keep it off.
//
// For each config key, one service is built from the fixture URL with the key
// set to its default, or to an empty value when it has none. Another is built
// from the URL that service's config writes. Each sends with a title at every
// level, since a service may map any level onto its default and some map it
// only for titled messages.
// The two services must send alike as [sameSends] judges it. How often they
// dial may differ. A key whose default the fixture URL cannot take is skipped.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//
// Returns:
//   - failure: a failExplicitDefaultLost failure, a failInit or failPanic
//     failure from a send, or none.
func runExplicitDefaults(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if result.kind != failNone || config == nil {
		return result
	}

	// A config whose key stays at its default writes the URL it would write
	// without the key, so many keys share a read-back URL. Each read-back URL
	// is sent once per level.
	readBackSends := map[string]variantSend{}

	for _, node := range format.GetConfigFormat(config).Items {
		field := node.Field()
		if len(field.Keys) == 0 {
			continue
		}

		explicitURL := withURLQuery(t, fx.url, field.Keys[0], field.DefaultValue)

		explicit, result := fixtureConfig(t, explicitURL)
		if result.kind == failInit {
			continue
		}

		readBackURL := explicit.GetURL().String()

		for _, level := range contractLevels {
			want, result := sendLevel(t, fx, explicitURL, level, (*env).locate)
			if result.kind != failNone {
				return result
			}

			sendKey := level.String() + " " + readBackURL

			got, sent := readBackSends[sendKey]
			if !sent {
				if got, result = sendLevel(t, fx, readBackURL, level, (*env).locate); result.kind != failNone {
					return result
				}

				readBackSends[sendKey] = got
			}

			same, result := sameSends(t, &got, &want, func() (variantSend, failure) {
				return sendLevel(t, fx, explicitURL, level, (*env).locate)
			})
			if result.kind != failNone {
				return result
			}

			if !same {
				return fail(failExplicitDefaultLost,
					"at the %s level, %s %s, but %s, the URL its config writes, %s",
					level, explicitURL, &want, readBackURL, &got)
			}
		}
	}

	return failure{}
}

// sendLevel sends a titled message through a service built from a URL, with
// the level param.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture whose injected client and dialer answer the send.
//   - rawURL: the service URL.
//   - level: the message level to send at.
//   - locate: builds the service from the URL, initialized or with only its
//     config.
//
// Returns:
//   - variantSend: what the send did.
//   - failure: a failInit or failPanic failure, or none.
func sendLevel(
	t *testing.T,
	fx *fixture,
	rawURL string,
	level types.MessageLevel,
	locate func(*env, *testing.T) (types.Service, error),
) (variantSend, failure) {
	t.Helper()

	var (
		send   variantSend
		result failure
	)

	located := *fx
	located.url = rawURL

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, &located, false)
		env.recordSent = true

		service, err := locate(env, t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		params := types.Params{}
		params.SetTitle("contract title")
		params.SetLevel(level)

		send, result = env.sendRecorded(service, &params)
	})

	return send, result
}

// runConfigOnlyService verifies that a service built with only its config
// sends as the service Initialize built from the same URL.
//
// A caller can build a service as a zero value with its Config field set and
// never call Initialize. Its send then has no state that Initialize sets up,
// such as the resolver that maps the level param onto a key. Both services
// send a titled message at every level. They must make the same requests to
// the same endpoints and return the same error. How often they dial may
// differ.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//
// Returns:
//   - failure: a failConfigOnlyDiffers failure, a failInit or failPanic
//     failure from a send, or none.
func runConfigOnlyService(t *testing.T, fx *fixture) failure {
	t.Helper()

	for _, level := range contractLevels {
		want, result := sendLevel(t, fx, fx.url, level, (*env).locate)
		if result.kind != failNone {
			return result
		}

		got, result := sendLevel(t, fx, fx.url, level, (*env).locateConfigOnly)
		if result.kind != failNone {
			return result
		}

		same, result := sameSends(t, &got, &want, func() (variantSend, failure) {
			return sendLevel(t, fx, fx.url, level, (*env).locate)
		})
		if result.kind != failNone {
			return result
		}

		if !same {
			return fail(failConfigOnlyDiffers,
				"at the %s level, the service built with only its config %s, but the initialized service %s",
				level, &got, &want)
		}
	}

	return failure{}
}

// runURLReplacesConfig verifies that reading a service URL leaves nothing of
// what the config held before.
//
// It reads the fixture's URL, and each URL of [shorterURLs], into a config
// whose exported fields all hold values other than the expected ones. The
// result must be the config that Initialize builds from the same URL. A URL
// that Initialize rejects is read into the fixture's config and must be
// rejected too, so an earlier valid value cannot make up for a missing part.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//
// Returns:
//   - failure: a failConfigKept failure, a failInit failure when the fixture
//     fails to initialize, or none.
func runURLReplacesConfig(t *testing.T, fx *fixture) failure {
	t.Helper()

	base, result := fixtureConfig(t, fx.url)
	if result.kind != failNone {
		return result
	}

	if reflect.ValueOf(base).Elem().Kind() != reflect.Struct {
		return failure{}
	}

	for _, rawURL := range append([]string{fx.url}, shorterURLs(t, fx.url)...) {
		want, initFailure := fixtureConfig(t, rawURL)

		got := cloneConfig(t, base)
		if initFailure.kind == failNone {
			got = refilledConfig(t, base, want)
		}

		serviceURL, err := url.Parse(rawURL)
		require.NoError(t, err)

		err = got.SetURL(serviceURL)

		switch {
		case initFailure.kind != failNone && err == nil:
			return fail(failConfigKept, "a filled config accepted %s, which a new service rejects: %s", rawURL, initFailure.detail)
		case initFailure.kind != failNone:
			continue
		case err != nil:
			return fail(failConfigKept, "a filled config rejected %s: %v", rawURL, err)
		}

		if !reflect.DeepEqual(got, want) {
			return fail(failConfigKept, "reading %s into a filled config gave %+v, but a new service has %+v", rawURL, got, want)
		}
	}

	return failure{}
}

// shorterURLs returns copies of a service URL that each leave out one part.
//
// The parts are each query key, the password, the whole userinfo, the port,
// the path, and the fragment. A part that the URL does not have is skipped.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//
// Returns:
//   - []string: the shorter URLs.
func shorterURLs(t *testing.T, rawURL string) []string {
	t.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	var rawURLs []string

	// add keeps the URL that cut leaves, unless cut removed nothing.
	add := func(cut func(shorter *url.URL)) {
		shorter := *parsed
		cut(&shorter)

		if text := shorter.String(); text != parsed.String() {
			rawURLs = append(rawURLs, text)
		}
	}

	add(func(shorter *url.URL) { shorter.User = nil })

	if _, hasPassword := parsed.User.Password(); hasPassword {
		add(func(shorter *url.URL) { shorter.User = url.User(parsed.User.Username()) })
	}

	add(func(shorter *url.URL) { shorter.Host = strings.TrimSuffix(parsed.Host, ":"+parsed.Port()) })
	add(func(shorter *url.URL) { shorter.Path, shorter.RawPath = "", "" })
	add(func(shorter *url.URL) { shorter.Fragment, shorter.RawFragment = "", "" })

	for key := range parsed.Query() {
		add(func(shorter *url.URL) {
			query := parsed.Query()
			query.Del(key)
			shorter.RawQuery = query.Encode()
		})
	}

	slices.Sort(rawURLs)

	return rawURLs
}

// refilledConfig returns a copy of a config whose exported fields all differ
// from those of another config. The test fails for a field with a config key
// when it has no other value to give.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//   - unwanted: the config to differ from, of the same type.
//
// Returns:
//   - types.ServiceConfig: the copy.
func refilledConfig(t *testing.T, config, unwanted types.ServiceConfig) types.ServiceConfig {
	t.Helper()

	refilled := cloneConfig(t, config)
	unwantedValue := reflect.ValueOf(unwanted).Elem()

	for field, value := range reflect.ValueOf(refilled).Elem().Fields() {
		if !field.IsExported() || field.Anonymous {
			continue
		}

		other, ok := otherValue(unwantedValue.FieldByIndex(field.Index))
		if !ok {
			require.Empty(t, field.Tag.Get("key"), "%T.%s has a key but no other value", config, field.Name)

			continue
		}

		value.Set(other)
	}

	return refilled
}

// otherValue returns a value of the same type that differs from the given one.
// A list or map gets one element, or none when it already holds just that one.
// The element is the zero value when [sampleValue] has none for its type.
//
// Parameters:
//   - value: the value to differ from.
//
// Returns:
//   - reflect.Value: the other value.
//   - bool: false when the type's kind has no other value here.
func otherValue(value reflect.Value) (reflect.Value, bool) {
	valueType := value.Type()

	switch valueType.Kind() {
	case reflect.Bool:
		return reflect.ValueOf(!value.Bool()).Convert(valueType), true
	case reflect.Slice:
		list := reflect.MakeSlice(valueType, 1, 1)
		if sample, ok := sampleValue(valueType.Elem()); ok {
			list.Index(0).Set(sample)
		}

		if reflect.DeepEqual(list.Interface(), value.Interface()) {
			list = reflect.MakeSlice(valueType, 0, 0)
		}

		return list, true
	case reflect.Map:
		entries := reflect.MakeMap(valueType)

		key, ok := sampleValue(valueType.Key())
		if ok {
			entries.SetMapIndex(key, reflect.Zero(valueType.Elem()))
		}

		if reflect.DeepEqual(entries.Interface(), value.Interface()) {
			entries = reflect.MakeMap(valueType)
		}

		return entries, ok
	default:
		sample, ok := sampleValue(valueType)
		if ok && sample.Equal(value) {
			sample = reflect.Zero(valueType)
		}

		return sample, ok
	}
}

// runCheckedConfig verifies that a service checks the config of each send as
// reading a service URL checks it. It sends with the configs of
// [configVariants], such as the zero value of the service's config type, as a
// caller building one in code would leave it.
// When reading such a config's own URL back fails, the send must fail too. It
// must fail without a panic and before any request or dial. The check skips a
// service without an exported Config field.
func runCheckedConfig(t *testing.T, fx *fixture) failure {
	t.Helper()

	variants, result := configVariants(t, fx)
	if result.kind != failNone {
		return result
	}

	for _, variant := range variants {
		if variant.readBackErr == nil {
			continue
		}

		send, result := sendVariant(t, fx, variant.config)
		if result.kind != failNone {
			return result
		}

		// A request through http.DefaultTransport or another uninjected
		// transport counts as a request too.
		if send.err == nil || send.requests > 0 || send.dials > 0 {
			return fail(failUncheckedConfig,
				"a send with %s, whose URL reads back with %v, returned %v after %d request(s) and %d dial(s)",
				variant.name, variant.readBackErr, send.err, send.requests, send.dials)
		}
	}

	return failure{}
}

// runSendLikeReadBack verifies that a send treats a config as reading its own
// URL would. It uses the same configs as the checked_config check.
// When reading such a config's URL back succeeds, a send with the config must
// do what a send with the config read back does, as [sameSends] judges it. A
// default that reading a URL applies, such as a host or port, then applies to
// a config built in code too.
//
// Each enum field must also read back unchanged, because a send that stops at
// the dial does not show a changed value. [inferredEnumFields] lists the
// exceptions.
func runSendLikeReadBack(t *testing.T, fx *fixture) failure {
	t.Helper()

	variants, result := configVariants(t, fx)
	if result.kind != failNone {
		return result
	}

	for _, variant := range variants {
		if variant.readBackErr != nil {
			continue
		}

		for name := range variant.config.Enums() {
			set := reflect.ValueOf(variant.config).Elem().FieldByName(name).Int()
			readBack := reflect.ValueOf(variant.readBack).Elem().FieldByName(name).Int()

			if set == 0 && slices.Contains(inferredEnumFields[fx.scheme], name) {
				continue
			}

			if readBack != set {
				return fail(failReadBackDiffers, "%s reads back from its URL with %s set to %d", variant.name, name, readBack)
			}
		}

		send, result := sendVariant(t, fx, variant.config)
		if result.kind != failNone {
			return result
		}

		readBack, result := sendVariant(t, fx, variant.readBack)
		if result.kind != failNone {
			return result
		}

		same, result := sameSends(t, &send, &readBack, func() (variantSend, failure) {
			return sendVariant(t, fx, variant.readBack)
		})
		if result.kind != failNone {
			return result
		}

		if !same {
			return fail(failReadBackDiffers,
				"a send with %s %s, but a send with the config read back from its URL %s",
				variant.name, &send, &readBack)
		}
	}

	return failure{}
}

// runPathSegments verifies that each string config value stays in its part of
// the request paths. For each exported string or string-list field of the
// fixture's config, [pathBaseline] finds a plain value that reaches a request
// URL, and that send is the baseline. A field whose values never reach a
// request URL is skipped, and so is a field whose plain value is a whole
// request URL. The field is then set to "." and "..", and to the plain value
// followed by each of [pathSegmentSuffixes]. Every request of such a send
// must keep the baseline's host, unless the field names the server. Its query
// keys must be exactly those of one baseline request, and it must add no
// fragment. Its escaped path must hold no "." or ".." segment, and the same
// number of segments as a baseline request, unless [subpathFields] lists the
// field. A send that fails before any request passes.
func runPathSegments(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	config, result := fixtureConfig(t, fx.url)
	if result.kind != failNone {
		return result
	}

	for structField, value := range reflect.ValueOf(config).Elem().Fields() {
		isText := value.Kind() == reflect.String ||
			value.Kind() == reflect.Slice && value.Type().Elem().Kind() == reflect.String
		if !structField.IsExported() || !isText {
			continue
		}

		plain, baseline, result := pathBaseline(t, fx, config, structField.Index, value)
		if result.kind != failNone {
			return result
		}

		// A field that is a whole request URL, such as a workflow webhook,
		// chooses every part of the request by design.
		if plain == "" || slices.ContainsFunc(baseline.urls, func(base *url.URL) bool { return base.String() == plain }) {
			continue
		}

		reference := pathReference{
			urls:      baseline.urls,
			queryKeys: nil,
			// A field that names the server sends its baseline to that host.
			hostField: slices.ContainsFunc(baseline.urls, func(base *url.URL) bool { return base.Hostname() == plain }),
			subpath:   slices.Contains(subpathFields[fx.scheme], structField.Name),
		}

		for _, base := range baseline.urls {
			reference.queryKeys = append(reference.queryKeys, sortedQueryKeys(base))
		}

		texts := []string{".", ".."}
		for _, suffix := range pathSegmentSuffixes {
			texts = append(texts, plain+suffix)
		}

		for _, text := range texts {
			send, result := sendVariant(t, fx, withText(t, config, structField.Index, text))
			if result.kind != failNone {
				return result
			}

			for _, requestURL := range send.urls {
				if reason := reference.leftSegment(requestURL); reason != "" {
					return fail(failPathSegmentLeft, "a send with %s set to %q %s", structField.Name, text, reason)
				}
			}
		}
	}

	return failure{}
}

// pathBaseline finds the plain value that the path_segments check builds a
// field's other values on. It tries [pathSegmentMarker] first, then the
// fixture's own value for a field whose format rejects the marker, such as a
// token. It picks the first one that a request URL of its send holds.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//   - config: the fixture's config.
//   - index: the index of the string or string-list field.
//   - value: the field's value in the fixture's config.
//
// Returns:
//   - string: the plain value, or "" when no request URL holds either one.
//   - variantSend: the send with the plain value.
//   - failure: a failInit or failPanic failure, or none.
func pathBaseline(t *testing.T, fx *fixture, config types.ServiceConfig, index []int, value reflect.Value) (string, variantSend, failure) {
	t.Helper()

	candidates := []string{pathSegmentMarker}

	if value.Kind() == reflect.String && value.Len() > 0 {
		candidates = append(candidates, value.String())
	} else if value.Kind() == reflect.Slice && value.Len() > 0 {
		candidates = append(candidates, value.Index(0).String())
	}

	for _, candidate := range candidates {
		send, result := sendVariant(t, fx, withText(t, config, index, candidate))
		if result.kind != failNone {
			return "", variantSend{}, result
		}

		escapes := []string{candidate, url.PathEscape(candidate), url.QueryEscape(candidate)}
		if slices.ContainsFunc(send.urls, func(requestURL *url.URL) bool {
			full := requestURL.String()

			return slices.ContainsFunc(escapes, func(escaped string) bool { return strings.Contains(full, escaped) })
		}) {
			return candidate, send, failure{}
		}
	}

	return "", variantSend{}, failure{}
}

// withText returns a copy of config whose field holds text, as the only
// element of a string-list field.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//   - index: the index of the string or string-list field to set.
//   - text: the text.
//
// Returns:
//   - types.ServiceConfig: the copy.
func withText(t *testing.T, config types.ServiceConfig, index []int, text string) types.ServiceConfig {
	t.Helper()

	if reflect.ValueOf(config).Elem().FieldByIndex(index).Kind() != reflect.String {
		return withList(t, config, index, []string{text})
	}

	changed := cloneConfig(t, config)
	reflect.ValueOf(changed).Elem().FieldByIndex(index).SetString(text)

	return changed
}

// withList returns a copy of config whose string-list field holds list.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//   - index: the index of the string-list field to set.
//   - list: the elements.
//
// Returns:
//   - types.ServiceConfig: the copy.
func withList(t *testing.T, config types.ServiceConfig, index []int, list []string) types.ServiceConfig {
	t.Helper()

	changed := cloneConfig(t, config)
	value := reflect.ValueOf(changed).Elem().FieldByIndex(index)
	value.Set(reflect.ValueOf(list).Convert(value.Type()))

	return changed
}

// schemeFixtureSets reports whether a fixture of a scheme sets a config field.
//
// A check that cannot give the field a sample on one fixture judges it on the
// fixture that sets it.
//
// Parameters:
//   - t: the test.
//   - scheme: the scheme whose fixtures are read.
//   - field: the name of a slice field of the scheme's config.
//
// Returns:
//   - bool: true when a fixture of the scheme reads with the field holding
//     elements.
func schemeFixtureSets(t *testing.T, scheme, field string) bool {
	t.Helper()

	for _, fx := range fixtures {
		if fx.scheme != scheme {
			continue
		}

		config, result := fixtureConfig(t, fx.url)
		if result.kind == failNone && config != nil && reflect.ValueOf(config).Elem().FieldByName(field).Len() > 0 {
			return true
		}
	}

	return false
}

// leftSegment reports how a request URL differs from every baseline request
// in a way that shows a config value left its segment. A dot segment counts
// whether it is written as is or percent-encoded, since a server may decode it
// before routing. A fragment that no baseline request has counts too, since a
// value cut off at a # never reaches the server. The dot segments are checked
// here, without the util helpers the services call, so a fault in those
// helpers fails the check.
//
// Parameters:
//   - requestURL: the request URL to judge.
//
// Returns:
//   - string: what differs, or "" when the request stays within its parts.
func (r *pathReference) leftSegment(requestURL *url.URL) string {
	path := requestURL.EscapedPath()

	for segment := range strings.SplitSeq(path, "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil {
			decoded = segment
		}

		if decoded == "." || decoded == ".." {
			return fmt.Sprintf("sent the path %q, which holds a dot segment", path)
		}
	}

	if requestURL.Fragment != "" && !slices.ContainsFunc(r.urls, func(base *url.URL) bool { return base.Fragment == requestURL.Fragment }) {
		return fmt.Sprintf("sent the fragment %q, which cut the value off", requestURL.Fragment)
	}

	if !r.hostField && !slices.ContainsFunc(r.urls, func(base *url.URL) bool { return base.Host == requestURL.Host }) {
		return fmt.Sprintf("sent a request to the host %q", requestURL.Host)
	}

	segments := strings.Count(path, "/")
	if !r.subpath && !slices.ContainsFunc(r.urls, func(base *url.URL) bool { return strings.Count(base.EscapedPath(), "/") == segments }) {
		return fmt.Sprintf("sent the path %q, which has another number of segments", path)
	}

	if keys := sortedQueryKeys(requestURL); !slices.ContainsFunc(r.queryKeys, func(base []string) bool { return slices.Equal(base, keys) }) {
		return fmt.Sprintf("sent the query keys %q, which no baseline request has", keys)
	}

	return ""
}

// sortedQueryKeys returns the query keys of a URL, sorted.
//
// Parameters:
//   - requestURL: the URL.
//
// Returns:
//   - []string: the keys.
func sortedQueryKeys(requestURL *url.URL) []string {
	return slices.Sorted(maps.Keys(requestURL.Query()))
}

// runEmptyListElements verifies that a list setting with an empty element works
// as the list without it.
//
// For each exported string-list field of the fixture's config, the baseline
// config holds the field's own elements. A field that the fixture leaves empty
// holds the element [listSamples] gives it, or [sampleText], which must read
// back. A sample that does not read back alone, such as one that needs other
// settings, is skipped when another fixture of the scheme sets the field,
// since the check judges the field on that fixture. Each variant inserts an
// empty element at one position of the baseline list, from before the first
// element to after the last. One more variant holds only an empty element,
// and its baseline holds no elements. Each variant is judged against its
// baseline by [compareEmptyElement].
func runEmptyListElements(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if result.kind != failNone || config == nil {
		return result
	}

	for structField, value := range reflect.ValueOf(config).Elem().Fields() {
		if !structField.IsExported() || value.Kind() != reflect.Slice || value.Type().Elem().Kind() != reflect.String {
			continue
		}

		list, _ := reflect.TypeAssert[[]string](value.Convert(reflect.TypeFor[[]string]()))
		sampled := len(list) == 0

		if sampled {
			sample, ok := listSamples[fx.scheme][structField.Name]
			if !ok {
				sample = sampleText
			}

			list = []string{sample}
		}

		baseline := configVariant{config: withList(t, config, structField.Index, list), name: fmt.Sprintf("%s %q", structField.Name, list)}
		empty := configVariant{config: withList(t, config, structField.Index, nil), name: structField.Name + " []"}

		for _, readVariant := range []*configVariant{&baseline, &empty} {
			if result := readVariant.readOwnURL(t); result.kind != failNone {
				return result
			}
		}

		// A sample that fails to read back would fail every send alike, so the
		// check could not see what the empty element changes.
		if sampled && baseline.readBackErr != nil {
			if schemeFixtureSets(t, fx.scheme, structField.Name) {
				continue
			}

			t.Fatalf("the sample %s reads back with %v; give the field a valid element in listSamples or a fixture that sets it",
				baseline.name, baseline.readBackErr)
		}

		// pair is a variant list with the baseline it is judged against.
		type pair struct {
			baseline *configVariant
			list     []string
		}

		pairs := []pair{{baseline: &empty, list: []string{""}}}
		for position := range len(list) + 1 {
			pairs = append(pairs, pair{baseline: &baseline, list: slices.Insert(slices.Clone(list), position, "")})
		}

		for _, pair := range pairs {
			variant := configVariant{
				config: withList(t, config, structField.Index, pair.list),
				name:   fmt.Sprintf("%s %q", structField.Name, pair.list),
			}

			if result := compareEmptyElement(t, fx, pair.baseline, &variant); result.kind != failNone {
				return result
			}
		}
	}

	return failure{}
}

// compareEmptyElement reports a variant of the empty_list_elements check that
// reads back or sends unlike its baseline.
//
// Reading the variant's URL back must give the result of reading the
// baseline's URL back. A send with the variant must send as a send with the
// baseline does, as [sameSends] judges it. It must also dial as often.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//   - baseline: the config with the list as it is, already read back.
//   - variant: the config with an empty element in the list.
//
// Returns:
//   - failure: a failEmptyElementKept failure when the variant differs, a
//     failInit or failPanic failure from a send or a read-back, or none.
func compareEmptyElement(t *testing.T, fx *fixture, baseline, variant *configVariant) failure {
	t.Helper()

	if result := variant.readOwnURL(t); result.kind != failNone {
		return result
	}

	if variant.readBackText() != baseline.readBackText() {
		return fail(failEmptyElementKept, "%s reads back as %q, but %s as %q",
			variant.name, variant.readBackText(), baseline.name, baseline.readBackText())
	}

	want, result := sendVariant(t, fx, baseline.config)
	if result.kind != failNone {
		return result
	}

	got, result := sendVariant(t, fx, variant.config)
	if result.kind != failNone {
		return result
	}

	same, result := sameSends(t, &got, &want, func() (variantSend, failure) { return sendVariant(t, fx, baseline.config) })
	if result.kind != failNone {
		return result
	}

	// An empty element must not open another connection to the same address.
	// No service with a list field redials a refused broker a varying number
	// of times, so the counts are stable here.
	if !same || got.dials != want.dials {
		return fail(failEmptyElementKept,
			"a send with %s %s after %d dials, but a send with %s %s after %d dials",
			variant.name, &got, got.dials, baseline.name, &want, want.dials)
	}

	return failure{}
}

// String describes what a send did, for a failure message.
//
// Returns:
//   - string: the requests and endpoints of the send, how many requests it
//     made, and its error.
func (s *variantSend) String() string {
	return fmt.Sprintf("made %q to %q (%d requests) and returned %v", s.sent, s.endpoints, s.requests, s.err)
}

// sameSends reports whether a send did what a reference send did.
//
// The send must make as many requests as the reference, counting requests
// outside the injected client. It must dial the same addresses. How often it
// dials may differ, since a service that redials a refused broker until the
// deadline dials a varying number of times. Its requests must have the same
// headers, bodies, and endpoints. Its error must match too. When only the
// requests differ, again sends the reference once more. A word that differs
// between the two reference sends may then hold anything in got. A random
// transaction ID is such a word.
//
// Parameters:
//   - t: the test.
//   - got: the send to judge.
//   - want: the reference send.
//   - again: sends the reference once more.
//
// Returns:
//   - bool: whether got matches want.
//   - failure: a failure from sending the reference again, or none.
func sameSends(t *testing.T, got, want *variantSend, again func() (variantSend, failure)) (bool, failure) {
	t.Helper()

	if fmt.Sprint(got.err) != fmt.Sprint(want.err) {
		return false, failure{}
	}

	if got.requests != want.requests {
		return false, failure{}
	}

	if slices.Equal(got.sent, want.sent) && slices.Equal(got.endpoints, want.endpoints) {
		return true, failure{}
	}

	reference, result := again()
	if result.kind != failNone {
		return false, result
	}

	return matchAll(t, got.sent, want.sent, reference.sent) &&
		matchAll(t, got.endpoints, want.endpoints, reference.endpoints), failure{}
}

// matchAll reports whether each of got matches the text at its index in want,
// as [matchWords] judges it with again.
//
// Parameters:
//   - t: the test.
//   - got: the texts to check.
//   - want: the texts of one baseline send.
//   - again: the texts of a second baseline send.
//
// Returns:
//   - bool: whether got has as many texts as want and each matches.
func matchAll(t *testing.T, got, want, again []string) bool {
	t.Helper()

	if len(got) != len(want) || len(again) != len(want) {
		return false
	}

	for i := range want {
		if !matchWords(t, got[i], want[i], again[i]) {
			return false
		}
	}

	return true
}

// matchWords reports whether got equals want in every word where want and again
// agree.
//
// A word is a run of letters and digits, or a run of other characters. again is
// the same text from a second send with the same config, so a word that differs
// between them, such as a random transaction ID, may hold anything in got.
// Baseline texts that split into different numbers of words, as random base64
// can, cannot be compared word by word, so they stop the test.
//
// Parameters:
//   - t: the test.
//   - got: the text to check.
//   - want: the text of one baseline send.
//   - again: the text of a second baseline send.
//
// Returns:
//   - bool: whether got matches.
func matchWords(t *testing.T, got, want, again string) bool {
	t.Helper()

	gotWords := wordPattern.FindAllString(got, -1)
	wantWords := wordPattern.FindAllString(want, -1)
	againWords := wordPattern.FindAllString(again, -1)

	if len(againWords) != len(wantWords) {
		t.Fatalf("two sends with the same config differ in their words, so they cannot be compared: %q and %q", want, again)
	}

	if len(gotWords) != len(wantWords) {
		return false
	}

	for i := range wantWords {
		if wantWords[i] == againWords[i] && gotWords[i] != wantWords[i] {
			return false
		}
	}

	return true
}

// readBackText describes the result of reading the variant's own URL back.
//
// Returns:
//   - string: the URL of the config read back, or the error.
func (v *configVariant) readBackText() string {
	if v.readBackErr != nil {
		return "error: " + v.readBackErr.Error()
	}

	return v.readBack.GetURL().String()
}

// readOwnURL reads the variant's own URL back into a new config.
//
// The URL is written as text and located through a router, as a user stores
// and reads it. The config read back then starts from a new service rather
// than from the variant's own values, so a field the URL leaves out is missing
// from it. It records that config in readBack, or the error in readBackErr.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - failure: a failPanic failure when reading the URL panics, or none.
func (v *configVariant) readOwnURL(t *testing.T) failure {
	t.Helper()

	var readBack types.ServiceConfig

	panicMsg := recovering(func() {
		service, err := locateDefault(t, v.config.GetURL().String(), log.New(io.Discard, "", 0))
		if err != nil {
			v.readBackErr = err

			return
		}

		readBack = format.GetServiceConfig(service)
	})
	if panicMsg != "" {
		return fail(failPanic, "reading back %s %s", v.name, panicMsg)
	}

	if v.readBackErr == nil {
		v.readBack = readBack
	}

	return failure{}
}

// runParamsDoNotPersist verifies that params passed to Send apply to that send
// only: the service's exported Config is the same before and after the send.
// Services without an exported Config field are not checked.
func runParamsDoNotPersist(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		before, err := configSnapshot(service)
		if err != nil {
			t.Fatalf("snapshotting config: %v", err)
		}

		if before == nil {
			return
		}

		params := types.Params{}
		params.SetTitle("contract title")

		if result = env.send(service, &params); result.kind != failNone {
			return
		}

		after, err := configSnapshot(service)
		if err != nil {
			t.Fatalf("snapshotting config: %v", err)
		}

		if !bytes.Equal(before, after) {
			result = fail(failParamsPersisted, "Send with params changed the service config")
		}
	})

	return result
}

// configSnapshot encodes the configuration a service exposes in its exported Config
// field. The JSON encoding is a deep copy, so it also captures slices and maps a
// send might change in place. Params set only exported fields, which it covers.
//
// Parameters:
//   - service: the service to inspect.
//
// Returns:
//   - []byte: the encoded configuration, or nil when there is none to check.
//   - error: the encoding failure.
func configSnapshot(service types.Service) ([]byte, error) {
	field, ok := configField(service)
	if !ok || field.IsNil() {
		return nil, nil
	}

	encoded, err := json.Marshal(field.Interface())
	if err != nil {
		return nil, fmt.Errorf("encoding config: %w", err)
	}

	return encoded, nil
}

// runNilHTTPClient verifies that SetHTTPClient(nil) restores a usable default
// client: Send must not panic, must stop using the injected client, and must make
// its request through the default client. That request is observed either on
// http.DefaultTransport or as a blocked DNS lookup from a dedicated transport.
func runNilHTTPClient(t *testing.T, fx *fixture) failure {
	t.Helper()

	return runResetHTTPClient(t, fx, nil)
}

// runTypedNilHTTPClient verifies that a nil *http.Client restores the default
// client the same way an untyped nil does.
func runTypedNilHTTPClient(t *testing.T, fx *fixture) failure {
	t.Helper()

	return runResetHTTPClient(t, fx, (*http.Client)(nil))
}

// runNilPointerHTTPClient verifies that an injected client that is a nil
// pointer of a type other than *http.Client fails the send with
// types.ErrNilHTTPClient. It is injected through the router's options and
// through SetHTTPClient. The send must not panic, and must not fall back to
// the default client, which would bypass the client the caller meant to inject.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failNilClientUnreported, failDefaultTransport, failPanic, or
//     failInit failure, or the zero value.
func runNilPointerHTTPClient(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)
		nilClient := (*mockTypes.MockHTTPClient)(nil)

		// paths lists the ways a caller injects the nil client.
		paths := []struct {
			locate func() (types.Service, error)
			name   string
		}{
			{name: "router options", locate: func() (types.Service, error) {
				return env.locateWith(t, types.SenderOptions{HTTPClient: nilClient, DialContext: env.dial})
			}},
			{name: "SetHTTPClient", locate: func() (types.Service, error) {
				service, err := env.locate(t)
				if setter, ok := service.(types.HTTPClientSetter); ok && err == nil {
					setter.SetHTTPClient(nilClient)
				}

				return service, err
			}},
		}

		for _, path := range paths {
			service, err := path.locate()
			if err != nil {
				result = fail(failInit, "initialization failed: %v", err)

				return
			}

			defaultBefore, lookupBefore := defaultTransportHits.Load(), lookupHits.Load()

			if result = env.send(service, nil); result.kind != failNone {
				return
			}

			switch {
			case defaultTransportHits.Load() > defaultBefore || lookupHits.Load() > lookupBefore:
				result = fail(failDefaultTransport, "%s: Send fell back to the default client", path.name)
			case !errors.Is(env.sendErr, types.ErrNilHTTPClient):
				result = fail(failNilClientUnreported, "%s: Send returned %v", path.name, env.sendErr)
			default:
			}

			if result.kind != failNone {
				return
			}
		}
	})

	return result
}

// runResetHTTPClient injects a client, resets it with SetHTTPClient(reset), and
// checks the send as described in [runNilHTTPClient].
func runResetHTTPClient(t *testing.T, fx *fixture, reset types.HTTPClient) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		setter, ok := service.(types.HTTPClientSetter)
		if !ok {
			return
		}

		setter.SetHTTPClient(reset)

		httpBefore := env.httpCalls()
		defaultBefore, lookupBefore := defaultTransportHits.Load(), lookupHits.Load()

		if result = env.send(service, nil); result.kind != failNone {
			return
		}

		fallbackUsed := defaultTransportHits.Load() > defaultBefore || lookupHits.Load() > lookupBefore

		switch {
		case env.httpCalls() > httpBefore:
			result = fail(failInjectedAfterNil, "Send still used the injected client after SetHTTPClient(nil)")
		case fx.kind == netHTTP && !fallbackUsed:
			result = fail(failNoFallbackRequest, "Send made no request through the default client after SetHTTPClient(nil)")
		}
	})

	return result
}

// runClientFieldOrder verifies that a service's exported client field and
// SetHTTPClient follow last-write-wins. A field set before SetHTTPClient loses
// to it, and a field set after it wins. A field set back to nil restores the
// client from SetHTTPClient. A service without an exported client field passes.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failClientFieldOrder, failPanic, or failInit failure, or the
//     zero value.
func runClientFieldOrder(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		setter, isSetter := service.(types.HTTPClientSetter)

		field, hasField := clientField(service)
		if !isSetter || !hasField {
			return
		}

		var fieldCalls atomic.Int32

		answer := respond(fx, false)
		record := func(req *http.Request) (*http.Response, error) {
			fieldCalls.Add(1)

			return answer(req)
		}

		fieldClient := reflect.ValueOf(httpClientFunc(record))
		if field.Type() == reflect.TypeFor[*http.Client]() {
			fieldClient = reflect.ValueOf(&http.Client{Transport: roundTripperFunc(record)})
		}

		// sendThrough sends and reports whether only the expected client carried
		// the requests.
		sendThrough := func(step string, wantField bool) bool {
			fieldBefore, injectedBefore := fieldCalls.Load(), env.httpCalls()

			if result = env.send(service, nil); result.kind != failNone {
				return false
			}

			fieldUsed := fieldCalls.Load() > fieldBefore
			injectedUsed := env.httpCalls() > injectedBefore

			switch {
			case wantField && (!fieldUsed || injectedUsed):
				result = fail(failClientFieldOrder, "%s: Send did not use only the client field", step)
			case !wantField && (fieldUsed || !injectedUsed):
				result = fail(failClientFieldOrder, "%s: Send did not use only the client from SetHTTPClient", step)
			}

			return result.kind == failNone
		}

		field.Set(fieldClient)
		setter.SetHTTPClient(env.client)

		if !sendThrough("field set before SetHTTPClient", false) {
			return
		}

		field.Set(fieldClient)

		if !sendThrough("field set after SetHTTPClient", true) {
			return
		}

		field.SetZero()
		sendThrough("field set to nil", false)
	})

	return result
}

// clientField returns a service's exported HTTP client field, which callers
// can set in place of calling SetHTTPClient. The field holds an *http.Client
// or an interface that [types.HTTPClient] satisfies.
//
// Parameters:
//   - service: the located service.
//
// Returns:
//   - reflect.Value: the settable field.
//   - bool: whether the service has such a field.
func clientField(service types.Service) (reflect.Value, bool) {
	value := reflect.ValueOf(service)
	if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, false
	}

	clientType := reflect.TypeFor[types.HTTPClient]()

	for field, fieldValue := range value.Elem().Fields() {
		if !field.IsExported() || field.Anonymous {
			continue
		}

		isInterface := field.Type.Kind() == reflect.Interface && field.Type.NumMethod() > 0

		if field.Type == reflect.TypeFor[*http.Client]() || isInterface && clientType.Implements(field.Type) {
			return fieldValue, true
		}
	}

	return reflect.Value{}, false
}

// configField returns a service's exported Config field, which callers can
// read or replace in place of reading a service URL.
//
// Parameters:
//   - service: the located service.
//
// Returns:
//   - reflect.Value: the settable field, which may hold nil.
//   - bool: whether the service has a Config pointer field.
func configField(service types.Service) (reflect.Value, bool) {
	value := reflect.ValueOf(service)
	if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, false
	}

	field := value.Elem().FieldByName("Config")
	if !field.IsValid() || field.Kind() != reflect.Pointer {
		return reflect.Value{}, false
	}

	return field, true
}

// configVariants returns the configs that the checked_config and
// send_like_read_back checks send with, each with the result of reading its
// own URL back.
//
// They are the zero config of the service's config type and the fixture's
// config with each set exported field cleared in turn. Then come the fixture's
// config with each enum field set to each value of its enum and to each of
// [undefinedEnumValues]. The variants of [deprecatedVariants] follow, then the
// fixture's config with its Host field set to each of [invalidHosts], and last
// the variants of [subpathVariants].
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//
// Returns:
//   - []configVariant: the variants, or none for a service without an exported
//     Config field.
//   - failure: a failInit failure when the fixture fails to initialize, or a
//     failPanic failure when reading a variant's URL back panics.
func configVariants(t *testing.T, fx *fixture) ([]configVariant, failure) {
	t.Helper()

	service, err := locateDefault(t, fx.url, log.New(io.Discard, "", 0))
	if err != nil {
		return nil, fail(failInit, "initialization failed: %v", err)
	}

	field, ok := configField(service)
	if !ok || field.IsNil() {
		return nil, failure{}
	}

	fixtureConfig, ok := reflect.TypeAssert[types.ServiceConfig](field)
	require.True(t, ok, "%s is not a service config", field.Type())

	zero, ok := reflect.TypeAssert[types.ServiceConfig](reflect.New(field.Type().Elem()))
	require.True(t, ok, "%s is not a service config", field.Type())

	variants := []configVariant{{config: zero, name: "the zero config"}}

	for structField, value := range field.Elem().Fields() {
		if !structField.IsExported() || value.IsZero() {
			continue
		}

		cleared := cloneConfig(t, fixtureConfig)
		reflect.ValueOf(cleared).Elem().FieldByIndex(structField.Index).SetZero()

		variants = append(variants, configVariant{config: cleared, name: "the fixture's config without " + structField.Name})
	}

	variants = append(variants, enumVariants(t, fixtureConfig)...)
	variants = append(variants, deprecatedVariants(t, fixtureConfig)...)
	variants = append(variants, hostVariants(t, fixtureConfig)...)
	variants = append(variants, subpathVariants(t, fixtureConfig, subpathFields[fx.scheme])...)

	for i := range variants {
		if result := variants[i].readOwnURL(t); result.kind != failNone {
			return nil, result
		}
	}

	return variants, failure{}
}

// hostVariants returns copies of a config with its Host field set to each of
// [invalidHosts], or none for a config without a string Host field.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//
// Returns:
//   - []configVariant: the variants, not yet read back.
func hostVariants(t *testing.T, config types.ServiceConfig) []configVariant {
	t.Helper()

	field, ok := reflect.TypeOf(config).Elem().FieldByName("Host")
	if !ok || field.Type.Kind() != reflect.String {
		return nil
	}

	variants := make([]configVariant, 0, len(invalidHosts))

	for _, host := range invalidHosts {
		variants = append(variants, configVariant{
			config: withText(t, config, field.Index, host),
			name:   fmt.Sprintf("the fixture's config with Host set to %q", host),
		})
	}

	return variants
}

// subpathVariants returns copies of a config with each of the given subpath
// fields set to a path without a leading slash, as a config built in code may
// hold.
//
// Each field gets two copies, one with the config's host and one without it.
// A URL that writes such a path after an empty host reads back with the path's
// first segment as its host.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//   - fields: the names of the subpath fields, as [subpathFields] lists them.
//
// Returns:
//   - []configVariant: the variants, not yet read back.
func subpathVariants(t *testing.T, config types.ServiceConfig, fields []string) []configVariant {
	t.Helper()

	const unrootedPath = "sub/dir"

	configType := reflect.TypeOf(config).Elem()
	host, hasHost := configType.FieldByName("Host")
	variants := make([]configVariant, 0, 2*len(fields))

	for _, name := range fields {
		field, ok := configType.FieldByName(name)
		require.True(t, ok, "%s has no field %s", configType, name)

		unrooted := withText(t, config, field.Index, unrootedPath)
		variants = append(variants, configVariant{
			config: unrooted,
			name:   fmt.Sprintf("the fixture's config with %s set to %q", name, unrootedPath),
		})

		if hasHost && host.Type.Kind() == reflect.String {
			variants = append(variants, configVariant{
				config: withText(t, unrooted, host.Index, ""),
				name:   fmt.Sprintf("the fixture's config with %s set to %q and no Host", name, unrootedPath),
			})
		}
	}

	return variants
}

// enumVariants returns copies of a config with each enum field set to each
// value of its enum and to each of [undefinedEnumValues], in field name order.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//
// Returns:
//   - []configVariant: the variants, not yet read back.
func enumVariants(t *testing.T, config types.ServiceConfig) []configVariant {
	t.Helper()

	enums := config.Enums()
	variants := make([]configVariant, 0, len(enums)*len(undefinedEnumValues))

	for _, name := range slices.Sorted(maps.Keys(enums)) {
		enum := enums[name]
		values := slices.Clone(undefinedEnumValues)

		for _, valueName := range enum.Names() {
			values = append(values, enum.Parse(valueName))
		}

		for _, value := range values {
			// The format package reads only int fields as enums.
			changed := cloneConfig(t, config)
			reflect.ValueOf(changed).Elem().FieldByName(name).SetInt(int64(value))

			variants = append(variants, configVariant{
				config: changed,
				name:   fmt.Sprintf("the fixture's config with %s set to %d (%s)", name, value, enum.Print(value)),
			})
		}
	}

	return variants
}

// deprecatedVariants returns copies of a config with each deprecated field
// set in code and its replacement cleared, so the deprecated field decides.
//
// A field with a `deprecated` tag holds a sample of its type. A field with a
// `replacedby` tag holds each value that its `replacedvalues` tag maps, or a
// sample text when it has no mapping. The config read back from such a copy's
// URL holds the value in the replacement, so a send that ignores the
// deprecated field fails the send_like_read_back check when the replacement
// changes what the send does.
//
// Parameters:
//   - t: the test.
//   - config: the config to copy.
//
// Returns:
//   - []configVariant: the variants, not yet read back.
func deprecatedVariants(t *testing.T, config types.ServiceConfig) []configVariant {
	t.Helper()

	fieldsByKey := map[string]string{}

	for _, item := range format.GetConfigFormat(config).Items {
		if keys := item.Field().Keys; len(keys) > 0 {
			fieldsByKey[keys[0]] = item.Field().Name
		}
	}

	var variants []configVariant

	for field := range reflect.TypeOf(config).Elem().Fields() {
		var (
			replacement string
			values      []reflect.Value
		)

		if name, tagged := field.Tag.Lookup("deprecated"); tagged {
			sample, ok := sampleValue(field.Type)
			require.True(t, ok, "the check cannot set %s of type %s", field.Name, field.Type)

			replacement, values = name, []reflect.Value{sample}
		}

		if key, replaced := field.Tag.Lookup("replacedby"); replaced {
			replacement = fieldsByKey[strings.ToLower(key)]

			// A field without a mapping passes its values as written.
			for pair := range strings.SplitSeq(cmp.Or(field.Tag.Get("replacedvalues"), sampleText+"="+sampleText), ",") {
				from, _, _ := strings.Cut(pair, "=")
				values = append(values, reflect.ValueOf(from).Convert(field.Type))
			}
		}

		for _, value := range values {
			require.NotEmpty(t, replacement, "%s names no replacement field", field.Name)

			changed := cloneConfig(t, config)
			fields := reflect.ValueOf(changed).Elem()
			fields.FieldByName(replacement).SetZero()
			fields.FieldByIndex(field.Index).Set(value)

			variants = append(variants, configVariant{
				config: changed,
				name:   fmt.Sprintf("the fixture's config with %s set to %v in code", field.Name, value),
			})
		}
	}

	return variants
}

// sendVariant sends through a newly located fixture service whose config is
// replaced with a copy of config.
//
// Parameters:
//   - t: the test.
//   - fx: the fixture.
//   - config: the config to send with.
//
// Returns:
//   - variantSend: what the send did.
//   - failure: a failInit or failPanic failure, or none.
func sendVariant(t *testing.T, fx *fixture, config types.ServiceConfig) (variantSend, failure) {
	t.Helper()

	var (
		send   variantSend
		result failure
	)

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)
		env.recordSent = true

		service, err := env.locate(t)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		field, _ := configField(service)
		field.Set(reflect.ValueOf(cloneConfig(t, config)))

		send, result = env.sendRecorded(service, nil)
	})

	return send, result
}

// runNoSecretLeaks verifies that secrets from the service URL never appear in
// errors or logs when the transport fails. The injected client fails the way
// net/http does, with a *url.Error that carries the full request URL.
func runNoSecretLeaks(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, true)

		service, err := env.locate(t)
		result = env.checkLeaks(service, err)
	})

	return result
}

// runNoSecretLeaksDefault verifies that secrets never appear in errors or logs when
// a service uses its own default HTTP client. Requests through that client fail at
// the blocked http.DefaultTransport or DNS resolver, and net/http reports them
// with a *url.Error that carries the full request URL. An HTTP fixture must make
// that request, observed as in [runNilHTTPClient], so the check cannot pass
// without exercising the default client.
func runNoSecretLeaksDefault(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	synctest.Test(t, func(t *testing.T) {
		env := newEnv(t, fx, false)

		service, err := env.locateWithDefaultClient(t)
		defaultBefore, lookupBefore := defaultTransportHits.Load(), lookupHits.Load()

		if result = env.checkLeaks(service, err); result.kind != failNone || err != nil {
			return
		}

		requested := defaultTransportHits.Load() > defaultBefore || lookupHits.Load() > lookupBefore
		if fx.kind == netHTTP && !requested {
			result = fail(failNoDefaultRequest, "Send made no request through the default client")
		}
	})

	return result
}

// runNoSecretLeaksMalformed verifies that secrets never appear in errors or logs
// when a server repeats the request in a reply that net/http cannot parse, whose
// error quotes the malformed line. The line is a header of the reply first. It is
// then a trailer after the body of a success reply and of an error reply.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failSecretLeak, failNotInjected, or failPanic failure, or the
//     zero value.
func runNoSecretLeaksMalformed(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind != netHTTP {
		return failure{}
	}

	// chunkedBody ends where a trailer can follow.
	const chunkedBody = "Transfer-Encoding: chunked\r\n\r\n2\r\n{}\r\n0\r\n"

	for _, start := range []string{
		"HTTP/1.1 200 OK\r\n",
		"HTTP/1.1 200 OK\r\n" + chunkedBody,
		"HTTP/1.1 400 Bad Request\r\n" + chunkedBody,
	} {
		var result failure

		synctest.Test(t, func(t *testing.T) {
			env := newEnv(t, fx, false)

			var answered atomic.Bool

			service, err := env.locateWith(t, types.SenderOptions{HTTPClient: malformedReplies(start, &answered), DialContext: env.dial})

			if result = env.checkLeaks(service, err); result.kind == failNone && !answered.Load() {
				result = fail(failNotInjected, "Send made no request through the injected client")
			}
		})

		if result.kind != failNone {
			return result
		}
	}

	return failure{}
}

// runNoSecretLeaksEchoed verifies that secrets never appear in errors or logs when a
// server repeats the request in a reply that can be read. The reply is first a page
// that is not the provider's, as a gateway sends one. It is then the fixture's
// refusal, whose text repeats one part of the request at a time. Last, the refusal
// names each value of a config field with a `sensitive:"true"` tag, even one that the
// request did not hold. The status line of every reply repeats the whole request after
// the code. Each of the refusal's texts must still reach the error for one of the
// statuses. The check could otherwise pass on a reply the service ignores.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failSecretLeak, failNotInjected, failRefusalHidden, or failPanic
//     failure, or the zero value.
func runNoSecretLeaksEchoed(t *testing.T, fx *fixture) failure {
	t.Helper()

	// SMTP sends an HTTP request only for an OAuth2 token, whose reply the fixture
	// then holds.
	if fx.kind != netHTTP && fx.refusal == "" {
		return failure{}
	}

	pages := []func(parts [requestPartCount]string) string{
		func(parts [requestPartCount]string) string {
			return "<html><body>" + strings.Join(parts[:], " ") + "</body></html>"
		},
		func(parts [requestPartCount]string) string {
			return `{"request":` + quoteJSON(strings.Join(parts[:], " ")) + `}`
		},
		func(parts [requestPartCount]string) string { return strings.Join(parts[:], " ") },
		// A decoder names the repeated member in its error.
		func(parts [requestPartCount]string) string {
			name := quoteJSON(strings.Join(parts[:], " "))

			return `{` + name + `:1,` + name + `:1}`
		},
	}

	var refusals []func(parts [requestPartCount]string) string

	if fx.refusal != "" {
		for part := range requestPartCount {
			refusals = append(refusals, func(parts [requestPartCount]string) string {
				return strings.ReplaceAll(fx.refusal, `"`+refusalText+`"`, quoteJSON(refusalText+" "+parts[part]))
			})
		}

		config, result := fixtureConfig(t, fx.url)
		if result.kind != failNone {
			return result
		}

		for _, field := range sensitiveFields(t, config) {
			refusals = append(refusals, func([requestPartCount]string) string {
				return strings.ReplaceAll(fx.refusal, `"`+refusalText+`"`, quoteJSON(refusalText+" "+field.Value))
			})
		}
	}

	for i, reply := range slices.Concat(pages, refusals) {
		// Only a refusal is the provider's own reply, so no error has to show a page.
		shown := i < len(pages)

		for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
			var (
				result   failure
				answered atomic.Bool
			)

			// The client answers each request with the reply that repeats it.
			client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
				var body []byte

				if req.Body != nil {
					var err error
					if body, err = io.ReadAll(req.Body); err != nil {
						return nil, err
					}
				}

				answered.Store(true)

				answer := *fx
				answer.status = status
				parts := requestParts(req, body)
				answer.body = reply(parts)
				answer.contentType = http.DetectContentType([]byte(answer.body))

				res, err := respond(&answer, false)(req)
				if err == nil {
					// A status line cannot hold a line break.
					res.Status = strconv.Itoa(status) + " " + strings.Join(strings.Fields(strings.Join(parts[:], " ")), " ")
				}

				return res, err
			})

			synctest.Test(t, func(t *testing.T) {
				env := newEnv(t, fx, false)

				service, err := env.locateWith(t, types.SenderOptions{HTTPClient: client, DialContext: env.dial})
				result = env.checkLeaks(service, err)
				shown = shown || env.sendErr != nil && strings.Contains(env.sendErr.Error(), refusalText)
			})

			switch {
			case result.kind != failNone:
				return result
			case !answered.Load():
				return fail(failNotInjected, "Send made no request through the injected client")
			default:
			}
		}

		if !shown {
			return fail(failRefusalHidden, "no error shows what the provider said in refusal %d", i-len(pages)+1)
		}
	}

	return failure{}
}

// sensitiveFields returns the fields of a config with a `sensitive:"true"` tag. It
// reports a map or a list with the tag as an error, because the checks that use it
// look for one value.
//
// Parameters:
//   - t: the test.
//   - config: the config.
//
// Returns:
//   - []*format.ValueNode: the fields with their values, unset ones included.
func sensitiveFields(t *testing.T, config types.ServiceConfig) []*format.ValueNode {
	t.Helper()

	var fields []*format.ValueNode

	for _, item := range format.GetConfigFormat(config).Items {
		if !item.Field().Sensitive {
			continue
		}

		if value, ok := item.(*format.ValueNode); assert.True(t, ok, "%s holds more than one value", item.Field().Name) {
			fields = append(fields, value)
		}
	}

	return fields
}

// requestParts returns the parts of a request that a server can repeat, each as
// text.
//
// Parameters:
//   - req: the request.
//   - body: the request's body.
//
// Returns:
//   - [requestPartCount]string: the URL, the path and query without the host, the
//     headers, the body, and the body decoded as form data.
func requestParts(req *http.Request, body []byte) [requestPartCount]string {
	sent := req.Clone(req.Context())

	// net/http sends the user information of the URL as Basic credentials.
	if user := sent.URL.User; user != nil && sent.Header.Get("Authorization") == "" {
		password, _ := user.Password()
		sent.SetBasicAuth(user.Username(), password)
	}

	var headers strings.Builder

	_ = sent.Header.Write(&headers)

	form, err := url.QueryUnescape(string(body))
	if err != nil {
		form = string(body)
	}

	return [requestPartCount]string{req.URL.String(), req.URL.RequestURI(), headers.String(), string(body), form}
}

// quoteJSON returns text as a JSON string.
//
// Parameters:
//   - text: the text, which is valid UTF-8.
//
// Returns:
//   - string: the JSON string with its quotes.
func quoteJSON(text string) string {
	quoted, _ := json.Marshal(text) //nolint:errchkjson // A string always encodes.

	return string(quoted)
}

// malformedReplies returns an HTTP client whose connections all lead to a server
// in the test. The server answers each request with a reply that breaks off at a
// line net/http cannot parse. The line holds the whole request.
//
// Parameters:
//   - start: the reply up to the malformed line.
//   - answered: set to true once the server has read a request.
//
// Returns:
//   - *http.Client: the client.
func malformedReplies(start string, answered *atomic.Bool) *http.Client {
	dial := func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()

		go func() {
			defer func() { _ = server.Close() }()

			req, err := http.ReadRequest(bufio.NewReader(server))
			if err != nil {
				return
			}

			sent, err := httputil.DumpRequest(req, true)
			if err != nil {
				return
			}

			answered.Store(true)

			// The null byte makes the line malformed.
			line := strings.Join(strings.Fields(string(sent)), " ")
			_, _ = io.WriteString(server, start+"Request: "+line+"\x00\r\n\r\n")
		}()

		return client, nil
	}

	return &http.Client{Transport: &http.Transport{DialContext: dial, DialTLSContext: dial, DisableKeepAlives: true}}
}

// runStandardKeyNames verifies that every config key naming a TLS option is
// one of [standardKeys]. A key whose description starts with "Deprecated:",
// as the docs show it, is kept only for compatibility and is not checked.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failNonStandardKey or failInit failure, or the zero value.
func runStandardKeyNames(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	var keys []string

	for _, item := range format.GetConfigFormat(config).Items {
		if strings.HasPrefix(item.Field().Description, "Deprecated:") {
			continue
		}

		for _, key := range item.Field().Keys {
			if standardKeyPattern.MatchString(key) && !slices.Contains(standardKeys, key) {
				keys = append(keys, key)
			}
		}
	}

	if len(keys) > 0 {
		return fail(failNonStandardKey, "TLS option keys with nonstandard names: %s", strings.Join(keys, ", "))
	}

	return failure{}
}

// runKeyDescriptions verifies that every keyed config field has a description,
// which the docs and the CLI show.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failMissingDescription or failInit failure, or the zero value.
func runKeyDescriptions(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	var keys []string

	for _, item := range format.GetConfigFormat(config).Items {
		if field := item.Field(); len(field.Keys) > 0 && field.Description == "" {
			keys = append(keys, field.Keys[0])
		}
	}

	if len(keys) > 0 {
		return fail(failMissingDescription, "keys without a description: %s", strings.Join(keys, ", "))
	}

	return failure{}
}

// runURLParts verifies that each name in a config field's url tag is a part of
// a URL. The docs, the CLI, and the Playground place the field by its tag. A
// misspelled name parses as the query, like the name query itself, so they
// would show the field as a query prop. The tag names are read before parsing
// to tell the two apart.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failInvalidURLPart or failInit failure, or the zero value.
func runURLParts(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	var fields []string

	configType := reflect.Indirect(reflect.ValueOf(config)).Type()
	for field := range configType.Fields() {
		tag, ok := field.Tag.Lookup("url")
		if !ok {
			continue
		}

		for name := range strings.SplitSeq(tag, ",") {
			if format.ParseURLPart(name) == format.URLQuery && !strings.EqualFold(name, "query") {
				fields = append(fields, field.Name)

				break
			}
		}
	}

	if len(fields) > 0 {
		return fail(failInvalidURLPart, "fields whose url tag names no part of a URL: %s", strings.Join(fields, ", "))
	}

	return failure{}
}

// runDeprecatedFields verifies that the config URL holds no deprecated key, and
// that each deprecated config field has a valid tag. A value set only through a
// deprecated field must reach the config URL and come back in its replacement.
// Each value of a key that another key replaces must set the replacement as
// its mapping says, from the URL and from a field set in code.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failDeprecatedField or failInit failure, or the zero value.
func runDeprecatedFields(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	deprecatedKeys := deprecatedKeysOf(config)
	if reported := reportedDeprecatedKeys(config); !slices.Equal(deprecatedKeys, reported) {
		return fail(failDeprecatedField, "the resolver reports the deprecated keys %v, not %v", reported, deprecatedKeys)
	}

	if key := deprecatedKeyIn(config.GetURL(), deprecatedKeys); key != "" {
		return fail(failDeprecatedField, "the config URL holds the deprecated key %q", key)
	}

	configType := reflect.TypeOf(config)
	if configType.Kind() != reflect.Pointer || configType.Elem().Kind() != reflect.Struct {
		return failure{}
	}

	if _, err := format.SyncDeprecatedFields(cloneConfig(t, config)); err != nil {
		return fail(failDeprecatedField, "%v", err)
	}

	for field := range configType.Elem().Fields() {
		if replacement, tagged := field.Tag.Lookup("deprecated"); tagged {
			if result := checkDeprecatedField(t, config, field.Name, replacement, deprecatedKeys); result.kind != failNone {
				return result
			}
		}

		if _, replaced := field.Tag.Lookup("replacedby"); replaced {
			if result := checkReplacedField(t, fx.url, config, &field, deprecatedKeys); result.kind != failNone {
				return result
			}
		}
	}

	return failure{}
}

// checkDeprecatedField sets only a deprecated field on a copy of config and
// verifies that its value reaches the config URL and comes back in the
// replacement field.
//
// Parameters:
//   - t: the test for this case.
//   - config: the fixture's config.
//   - name: the deprecated field.
//   - replacement: the field that replaces it.
//   - deprecatedKeys: the config's deprecated keys, which the URL must not hold.
//
// Returns:
//   - failure: a failDeprecatedField failure, or the zero value.
func checkDeprecatedField(
	t *testing.T,
	config types.ServiceConfig,
	name, replacement string,
	deprecatedKeys []string,
) failure {
	t.Helper()

	clone := cloneConfig(t, config)
	fields := reflect.ValueOf(clone).Elem()

	sample, ok := sampleValue(fields.FieldByName(name).Type())
	if !ok {
		return fail(failDeprecatedField, "the check cannot set %s of type %s", name, fields.FieldByName(name).Type())
	}

	fields.FieldByName(replacement).SetZero()
	fields.FieldByName(name).Set(sample)

	configURL := clone.GetURL()
	if key := deprecatedKeyIn(configURL, deprecatedKeys); key != "" {
		return fail(failDeprecatedField, "the config URL holds the deprecated key %q", key)
	}

	restored, result := fixtureConfig(t, configURL.String())
	if restored == nil {
		return fail(failDeprecatedField, "the config URL with %s set does not parse: %s", name, result.detail)
	}

	if got := reflect.ValueOf(restored).Elem().FieldByName(replacement); !got.Equal(sample) {
		return fail(failDeprecatedField, "%s set to %v came back in %s as %v", name, sample, replacement, got)
	}

	return failure{}
}

// checkReplacedField verifies each value of a field whose keys another key
// replaces. A URL that sets the field's key to the value, and a copy of config
// with only the field set to it, must both give the replacement the value that
// the field's mapping names. The copy's config URL must hold no deprecated key.
//
// Parameters:
//   - t: the test for this case.
//   - rawURL: the fixture's service URL.
//   - config: the fixture's config.
//   - field: the replaced field.
//   - deprecatedKeys: the config's deprecated keys, which the URL must not hold.
//
// Returns:
//   - failure: a failDeprecatedField failure, or the zero value.
func checkReplacedField(
	t *testing.T,
	rawURL string,
	config types.ServiceConfig,
	field *reflect.StructField,
	deprecatedKeys []string,
) failure {
	t.Helper()

	replacementKey := strings.ToLower(field.Tag.Get("replacedby"))

	var replaced, replacement *format.FieldInfo

	for _, item := range format.GetConfigFormat(config).Items {
		switch keys := item.Field().Keys; {
		case item.Field().Name == field.Name:
			replaced = item.Field()
		case len(keys) > 0 && keys[0] == replacementKey:
			replacement = item.Field()
		default:
		}
	}

	if replaced == nil || len(replaced.Keys) == 0 || replacement == nil {
		return fail(failDeprecatedField, "%s names %q, which is no primary key of a keyed field", field.Name, replacementKey)
	}

	// A field without a mapping passes its values as written.
	mapping := sampleText + "=" + sampleText
	if tag, mapped := field.Tag.Lookup("replacedvalues"); mapped {
		mapping = tag
	}

	key := replaced.Keys[0]
	scratch := reflect.New(reflect.TypeOf(config).Elem()).Elem()

	for pair := range strings.SplitSeq(mapping, ",") {
		from, to, _ := strings.Cut(pair, "=")

		if valid, err := format.SetConfigField(scratch, replacement, to); !valid || err != nil {
			return fail(failDeprecatedField, "%s maps %q onto %q, which %s cannot hold", field.Name, from, to, replacement.Name)
		}

		expected := scratch.FieldByName(replacement.Name)

		read, result := fixtureConfig(t, withReplacedKey(t, rawURL, key, from, replacementKey))
		if read == nil {
			return fail(failDeprecatedField, "%s=%s does not parse: %s", key, from, result.detail)
		}

		if got := reflect.ValueOf(read).Elem().FieldByName(replacement.Name); !got.Equal(expected) {
			return fail(failDeprecatedField, "%s=%s set %s to %v, not %v", key, from, replacement.Name, got, expected)
		}

		clone := cloneConfig(t, config)
		fields := reflect.ValueOf(clone).Elem()
		fields.FieldByName(replacement.Name).SetZero()
		fields.FieldByName(field.Name).SetString(from)

		configURL := clone.GetURL()
		if found := deprecatedKeyIn(configURL, deprecatedKeys); found != "" {
			return fail(failDeprecatedField, "the config URL holds the deprecated key %q", found)
		}

		restored, result := fixtureConfig(t, configURL.String())
		if restored == nil {
			return fail(failDeprecatedField, "the config URL with %s set to %q does not parse: %s", field.Name, from, result.detail)
		}

		if got := reflect.ValueOf(restored).Elem().FieldByName(replacement.Name); !got.Equal(expected) {
			return fail(failDeprecatedField, "%s set to %q came back in %s as %v, not %v", field.Name, from, replacement.Name, got, expected)
		}
	}

	return failure{}
}

// withReplacedKey sets a replaced key in a service URL's query, after removing
// the key that replaces it in any spelling, so the replaced key decides.
//
// Parameters:
//   - t: the test for this case.
//   - rawURL: the service URL.
//   - key: the replaced key.
//   - value: the value to set.
//   - replacementKey: the key that replaces it.
//
// Returns:
//   - string: the service URL with the key set.
func withReplacedKey(t *testing.T, rawURL, key, value, replacementKey string) string {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	query := serviceURL.Query()
	for name := range query {
		if strings.EqualFold(name, replacementKey) {
			query.Del(name)
		}
	}

	query.Set(key, value)
	serviceURL.RawQuery = query.Encode()

	return serviceURL.String()
}

// runSendBudget verifies that a direct Send without a deadline bounds every
// request and dial by the service's send budget. The budget is what the
// service reports through [types.ServiceTimeout], or
// [types.DefaultSendTimeout].
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failBudget, failNotInjected, failPanic, or failInit failure, or
//     the zero value.
func runSendBudget(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind == netNone {
		return failure{}
	}

	var result failure

	synctest.Test(t, func(t *testing.T) {
		var (
			mu        sync.Mutex
			deadlines []time.Time
			missing   int
		)

		record := func(ctx context.Context) {
			mu.Lock()
			defer mu.Unlock()

			if deadline, ok := ctx.Deadline(); ok {
				deadlines = append(deadlines, deadline)
			} else {
				missing++
			}
		}

		answer := respond(fx, false)
		client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
			record(req.Context())

			return answer(req)
		})
		dial := func(ctx context.Context, _, address string) (net.Conn, error) {
			if !isDNSQuery(address) {
				record(ctx)
			}

			return nil, errDial
		}

		serviceRouter, err := router.NewWithOptions(
			log.New(io.Discard, "", 0),
			types.SenderOptions{HTTPClient: client, DialContext: dial},
		)
		require.NoError(t, err)

		service, err := serviceRouter.Locate(fx.url)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		t.Cleanup(func() { closeService(t, service) })

		budget := types.DefaultSendTimeout
		if reporter, ok := service.(types.ServiceTimeout); ok && reporter.ServiceTimeout(nil) > 0 {
			budget = reporter.ServiceTimeout(nil)
		}

		start := time.Now()

		if outcome := sendRecovering(service, nil); outcome.panicMsg != "" {
			result = fail(failPanic, "%s", outcome.panicMsg)

			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch {
		case missing+len(deadlines) == 0:
			result = fail(failNotInjected, "Send made no request or dial")
		case missing > 0:
			result = fail(failBudget, "%d of %d request(s) and dial(s) had no deadline", missing, missing+len(deadlines))
		default:
			for _, deadline := range deadlines {
				if !deadline.Equal(start.Add(budget)) {
					result = fail(failBudget, "a request or dial had a %v deadline, not the %v budget", deadline.Sub(start), budget)

					return
				}
			}
		}
	})

	return result
}

// runSendKeepsDeadline verifies that a send through SendContext with a
// caller's deadline gives every request and dial that deadline unchanged, so
// no request within the send adds a timeout of its own. A service without
// SendContext passes.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failDeadlineChanged, failNotInjected, failPanic, or failInit
//     failure, or the zero value.
func runSendKeepsDeadline(t *testing.T, fx *fixture) failure {
	t.Helper()

	if fx.kind == netNone {
		return failure{}
	}

	var result failure

	synctest.Test(t, func(t *testing.T) {
		var (
			mu        sync.Mutex
			deadlines []time.Time
			missing   int
		)

		record := func(ctx context.Context) {
			mu.Lock()
			defer mu.Unlock()

			if deadline, ok := ctx.Deadline(); ok {
				deadlines = append(deadlines, deadline)
			} else {
				missing++
			}
		}

		answer := respond(fx, false)
		client := httpClientFunc(func(req *http.Request) (*http.Response, error) {
			record(req.Context())

			return answer(req)
		})
		dial := func(ctx context.Context, _, address string) (net.Conn, error) {
			if !isDNSQuery(address) {
				record(ctx)
			}

			return nil, errDial
		}

		serviceRouter, err := router.NewWithOptions(
			log.New(io.Discard, "", 0),
			types.SenderOptions{HTTPClient: client, DialContext: dial},
		)
		require.NoError(t, err)

		service, err := serviceRouter.Locate(fx.url)
		if err != nil {
			result = fail(failInit, "initialization failed: %v", err)

			return
		}

		t.Cleanup(func() { closeService(t, service) })

		sender, ok := service.(types.ContextSender)
		if !ok {
			return
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()

		want, _ := ctx.Deadline()

		if panicMsg := recovering(func() { _ = sender.SendContext(ctx, "contract message", nil) }); panicMsg != "" {
			result = fail(failPanic, "%s", panicMsg)

			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch {
		case missing+len(deadlines) == 0:
			result = fail(failNotInjected, "SendContext made no request or dial")
		case missing > 0:
			result = fail(failDeadlineChanged, "%d of %d request(s) and dial(s) had no deadline", missing, missing+len(deadlines))
		default:
			for _, deadline := range deadlines {
				if !deadline.Equal(want) {
					result = fail(failDeadlineChanged, "a request or dial had a deadline %v before the caller's", want.Sub(deadline))

					return
				}
			}
		}
	})

	return result
}

// runConflictingKeys verifies that a URL giving one config key in two
// spellings fails to initialize with format.ErrConflictingKeys. The spellings
// are the key and its upper case. The key is the first one with a non-empty
// value, so the value is valid for both spellings. A service without such a
// key passes.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failConflictAccepted or failInit failure, or the zero value.
func runConflictingKeys(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil {
		return result
	}

	resolver := format.GetConfigQueryResolver(config)

	for _, key := range resolver.QueryFields() {
		value, err := resolver.Get(key)
		if err != nil || value == "" {
			continue
		}

		rawURL := withURLQuery(t, withURLQuery(t, fx.url, key, value), strings.ToUpper(key), value)

		if _, err := locateDefault(t, rawURL, log.New(io.Discard, "", 0)); !errors.Is(err, format.ErrConflictingKeys) {
			return fail(failConflictAccepted, "a URL with %q and %q was not rejected as conflicting: %v", key, strings.ToUpper(key), err)
		}

		return failure{}
	}

	return failure{}
}

// runPlaintextWarning verifies that a service with a disabletls key logs the
// shared plaintext warning once over two sends with TLS disabled. The sends go
// through the injected client and dialer, because the warning applies to them
// too.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failWarningCount, failPanic, or failInit failure, or the zero
//     value. A URL with disabletls that the service rejects passes.
func runPlaintextWarning(t *testing.T, fx *fixture) failure {
	t.Helper()

	config, result := fixtureConfig(t, fx.url)
	if config == nil || !hasKey(config, "disabletls") {
		return result
	}

	var warning string

	(&logging.Once{}).Plaintext(t.Context(), logFunc(func(msg string) { warning = msg }))

	synctest.Test(t, func(t *testing.T) {
		logs := &syncBuffer{}
		dial := func(context.Context, string, string) (net.Conn, error) { return nil, errDial }

		serviceRouter, err := router.NewWithOptions(
			log.New(logs, "", 0),
			types.SenderOptions{HTTPClient: httpClientFunc(respond(fx, false)), DialContext: dial},
		)
		require.NoError(t, err)

		// A scheme that always uses TLS, such as xmpps, rejects disabletls, so
		// it never sends without TLS.
		service, err := serviceRouter.Locate(withURLQuery(t, fx.url, "disabletls", "yes"))
		if err != nil {
			return
		}

		t.Cleanup(func() { closeService(t, service) })

		for range 2 {
			if outcome := sendRecovering(service, nil); outcome.panicMsg != "" {
				result = fail(failPanic, "%s", outcome.panicMsg)

				return
			}
		}

		if count := strings.Count(logs.String(), warning); count != 1 {
			result = fail(failWarningCount, "the plaintext warning was logged %d times over two sends", count)
		}
	})

	return result
}

// runLeveledLogs verifies that a service logs only leveled records, over sends
// that succeed and sends whose transport fails. A plain logger receives each
// record as a line that starts with its level, so a line without one was
// printed as text. The logger service's notification is the only text a
// service prints.
//
// With a working transport, the sends of HTTP services and of services without
// network access must succeed, so their success paths are checked. The dialer
// fails every TCP connection, so TCP services are checked on their failure
// paths only. Their package tests cover sends to a server.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//
// Returns:
//   - failure: a failInit, failPanic, failUnleveledLog, or failSendFailed
//     failure, or the zero value.
func runLeveledLogs(t *testing.T, fx *fixture) failure {
	t.Helper()

	var result failure

	for _, failTransport := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			env := newEnv(t, fx, failTransport)

			service, err := env.locate(t)
			if err != nil {
				result = fail(failInit, "initialization failed: %v", err)

				return
			}

			// A send that fails with a working transport is reported after the
			// log lines are checked, so it cannot hide an unleveled line.
			var sendErr error

			for range 2 {
				if result = env.send(service, nil); result.kind != failNone {
					return
				}

				if !failTransport && fx.kind != netTCP && env.sendErr != nil {
					sendErr = env.sendErr

					break
				}
			}

			for line := range strings.Lines(env.logs.String()) {
				line = strings.TrimSuffix(line, "\n")
				if fx.scheme == "logger" && line == "contract message" {
					continue
				}

				leveled := strings.HasPrefix(line, "DEBUG ") ||
					strings.HasPrefix(line, "INFO ") ||
					strings.HasPrefix(line, "WARN ")
				if !leveled || strings.Contains(line, "Warning:") {
					result = fail(failUnleveledLog, "logged %q", line)

					return
				}
			}

			if sendErr != nil {
				result = fail(failSendFailed, "send failed with a working transport: %v", sendErr)
			}
		})

		if result.kind != failNone {
			break
		}
	}

	return result
}

// runSkipTLSVerifyURL verifies that a service sends nothing to a server whose
// certificate cannot be verified, until its URL sets skiptlsverify.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//   - urls: the service URLs for the server.
//   - hits: counts the requests that reached the server.
//
// Returns:
//   - failure: a failUnverifiedAccepted or failSkipIgnored failure, or the zero
//     value.
func runSkipTLSVerifyURL(t *testing.T, _ *fixture, urls skipVerifyURLs, hits *atomic.Int32, _ string) failure {
	t.Helper()

	service, err := locateDefault(t, urls.base, log.New(io.Discard, "", 0))
	require.NoError(t, err)

	_ = sendRecovering(service, nil)

	if hits.Load() > 0 {
		return fail(failUnverifiedAccepted, "a request reached the server without skiptlsverify")
	}

	service, err = locateDefault(t, urls.skip, log.New(io.Discard, "", 0))
	if err != nil {
		return fail(failSkipIgnored, "the URL with skiptlsverify was rejected: %v", err)
	}

	_ = sendRecovering(service, nil)

	if hits.Load() == 0 {
		return fail(failSkipIgnored, "no request reached the server with skiptlsverify in the URL")
	}

	return failure{}
}

// runSkipTLSVerifyParams verifies that skiptlsverify in the send params lets a
// request reach a server whose certificate cannot be verified.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//   - urls: the service URLs for the server.
//   - hits: counts the requests that reached the server.
//
// Returns:
//   - failure: a failSkipIgnored failure, or the zero value.
func runSkipTLSVerifyParams(t *testing.T, _ *fixture, urls skipVerifyURLs, hits *atomic.Int32, _ string) failure {
	t.Helper()

	service, err := locateDefault(t, urls.base, log.New(io.Discard, "", 0))
	require.NoError(t, err)

	outcome := sendRecovering(service, &types.Params{"skiptlsverify": "yes"})

	if hits.Load() == 0 {
		return fail(
			failSkipIgnored,
			"no request reached the server with skiptlsverify in the params: %v%s",
			outcome.err, outcome.panicMsg,
		)
	}

	return failure{}
}

// runSkipTLSVerifyDeprecated verifies that each deprecated field that the
// skiptlsverify field replaces lets a request reach a server whose certificate
// cannot be verified, when it is set in code on a service read from a URL
// without skiptlsverify. Such fields change nothing that an injected client
// records, so the send_like_read_back check cannot see them. A service without
// such a field passes.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//   - urls: the service URLs for the server.
//   - hits: counts the requests that reached the server.
//
// Returns:
//   - failure: a failSkipIgnored failure, or the zero value.
func runSkipTLSVerifyDeprecated(t *testing.T, _ *fixture, urls skipVerifyURLs, hits *atomic.Int32, _ string) failure {
	t.Helper()

	config, result := fixtureConfig(t, urls.base)
	require.NotNil(t, config, result.detail)

	var replacement string

	for _, item := range format.GetConfigFormat(config).Items {
		if slices.Contains(item.Field().Keys, "skiptlsverify") {
			replacement = item.Field().Name
		}
	}

	for field := range reflect.TypeOf(config).Elem().Fields() {
		if name, tagged := field.Tag.Lookup("deprecated"); !tagged || name != replacement {
			continue
		}

		service, err := locateDefault(t, urls.base, log.New(io.Discard, "", 0))
		require.NoError(t, err)

		serviceConfig, ok := configField(service)
		require.True(t, ok, "the service has no Config field")
		serviceConfig.Elem().FieldByIndex(field.Index).SetBool(true)

		hits.Store(0)

		outcome := sendRecovering(service, nil)

		if hits.Load() == 0 {
			return fail(
				failSkipIgnored,
				"no request reached the server with %s set in code: %v%s",
				field.Name, outcome.err, outcome.panicMsg,
			)
		}
	}

	return failure{}
}

// runInsecureWarning verifies that the shared warning is logged once over two
// sends through the insecure default client, and not at all when the caller
// injected a client.
//
// Parameters:
//   - t: the test for this case.
//   - fx: the fixture under test.
//   - urls: the service URLs for the server.
//   - warning: the shared warning text.
//
// Returns:
//   - failure: a failWarningCount, failWarnedInjected, or failInit failure, or
//     the zero value.
func runInsecureWarning(t *testing.T, fx *fixture, urls skipVerifyURLs, _ *atomic.Int32, warning string) failure {
	t.Helper()

	logs := &syncBuffer{}

	service, err := locateDefault(t, urls.skip, log.New(logs, "", 0))
	if err != nil {
		return fail(failInit, "the URL with skiptlsverify was rejected: %v", err)
	}

	_ = sendRecovering(service, nil)
	_ = sendRecovering(service, nil)

	if count := strings.Count(logs.String(), warning); count != 1 {
		return fail(failWarningCount, "the warning was logged %d times over two sends", count)
	}

	injectedLogs := &syncBuffer{}

	serviceRouter, err := router.NewWithOptions(
		log.New(injectedLogs, "", 0),
		types.SenderOptions{HTTPClient: httpClientFunc(respond(fx, false))},
	)
	require.NoError(t, err)

	service, err = serviceRouter.Locate(urls.skip)
	require.NoError(t, err)

	_ = sendRecovering(service, nil)

	if strings.Contains(injectedLogs.String(), warning) {
		return fail(failWarnedInjected, "the warning was logged although the caller injected a client")
	}

	return failure{}
}

// fixtureConfig builds the service for rawURL through a router without
// injected clients and returns its config.
//
// Parameters:
//   - t: the test for this case.
//   - rawURL: the service URL.
//
// Returns:
//   - types.ServiceConfig: the service's config, or nil when it has none or
//     failed to initialize.
//   - failure: a failInit failure when the service failed to initialize.
func fixtureConfig(t *testing.T, rawURL string) (types.ServiceConfig, failure) {
	t.Helper()

	service, err := locateDefault(t, rawURL, log.New(io.Discard, "", 0))
	if err != nil {
		return nil, fail(failInit, "initialization failed: %v", err)
	}

	return format.GetServiceConfig(service), failure{}
}

// locateDefault builds the service for rawURL through a router without
// injected clients, so it uses its own default client. The service is closed
// when the test ends.
//
// Parameters:
//   - t: the test for this case.
//   - rawURL: the service URL.
//   - logger: receives the service's log output.
//
// Returns:
//   - types.Service: the service.
//   - error: the initialization error.
func locateDefault(t *testing.T, rawURL string, logger *log.Logger) (types.Service, error) {
	t.Helper()

	serviceRouter, err := router.NewWithOptions(logger, types.SenderOptions{})
	require.NoError(t, err)

	service, err := serviceRouter.Locate(rawURL)
	if err != nil {
		return nil, fmt.Errorf("locating service: %w", err)
	}

	t.Cleanup(func() { closeService(t, service) })

	return service, nil
}

// cloneConfig returns a copy of a config that points to a struct.
//
// Parameters:
//   - t: the test for this case.
//   - config: the config to copy.
//
// Returns:
//   - types.ServiceConfig: a pointer to a new copy of the struct.
func cloneConfig(t *testing.T, config types.ServiceConfig) types.ServiceConfig {
	t.Helper()

	value := reflect.ValueOf(config).Elem()
	clone := reflect.New(value.Type())
	clone.Elem().Set(value)

	cloned, ok := reflect.TypeAssert[types.ServiceConfig](clone)
	require.True(t, ok, "%T is not a service config", clone.Interface())

	return cloned
}

// sampleValue returns a value other than the zero value for a field type.
//
// Parameters:
//   - fieldType: the type of the field.
//
// Returns:
//   - reflect.Value: the sample, converted to fieldType.
//   - bool: false when the check has no sample for the type's kind.
func sampleValue(fieldType reflect.Type) (reflect.Value, bool) {
	switch fieldType.Kind() {
	case reflect.Bool:
		return reflect.ValueOf(true).Convert(fieldType), true
	case reflect.String:
		return reflect.ValueOf(sampleText).Convert(fieldType), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return reflect.ValueOf(1).Convert(fieldType), true
	default:
		return reflect.Value{}, false
	}
}

// hasKey reports whether a config has a field with key among its keys.
//
// Parameters:
//   - config: the service config.
//   - key: the key in lower case.
//
// Returns:
//   - bool: whether a field has the key.
func hasKey(config types.ServiceConfig, key string) bool {
	for _, item := range format.GetConfigFormat(config).Items {
		if slices.Contains(item.Field().Keys, key) {
			return true
		}
	}

	return false
}

// deprecatedKeysOf lists the deprecated keys that a config's fields declare.
// The keys of a field with a `replacedby` tag count too, since another key
// replaces them.
//
// They are read from the field declarations, not the resolver, so a key the
// resolver fails to register still counts.
//
// Parameters:
//   - config: the service config.
//
// Returns:
//   - []string: the deprecated keys in lower case, sorted.
func deprecatedKeysOf(config types.ServiceConfig) []string {
	var keys []string

	configType := reflect.TypeOf(config)
	isStruct := configType.Kind() == reflect.Pointer && configType.Elem().Kind() == reflect.Struct

	for _, item := range format.GetConfigFormat(config).Items {
		field := item.Field()
		keys = append(keys, field.DeprecatedKeys...)

		if !isStruct {
			continue
		}

		if declared, found := configType.Elem().FieldByName(field.Name); found {
			if _, replaced := declared.Tag.Lookup("replacedby"); replaced {
				keys = append(keys, field.Keys...)
			}
		}
	}

	slices.Sort(keys)

	return slices.Compact(keys)
}

// reportedDeprecatedKeys lists the deprecated keys that a config's resolver
// reports among params that hold every key it knows.
//
// Parameters:
//   - config: the service config.
//
// Returns:
//   - []string: the deprecated keys in lower case, sorted.
func reportedDeprecatedKeys(config types.ServiceConfig) []string {
	resolver := format.NewPropKeyResolver(config)

	params := types.Params{}
	for _, key := range resolver.QueryFields() {
		params[key] = ""
	}

	deprecations := resolver.DeprecatedParams(config, &params)
	keys := make([]string, 0, len(deprecations))

	for _, deprecation := range deprecations {
		keys = append(keys, deprecation.Name)
	}

	return keys
}

// deprecatedKeyIn returns a deprecated key that a config URL's query holds.
//
// Parameters:
//   - configURL: the config URL.
//   - deprecatedKeys: the deprecated keys in lower case.
//
// Returns:
//   - string: a deprecated key in the query, or "" when there is none.
func deprecatedKeyIn(configURL *url.URL, deprecatedKeys []string) string {
	for key := range configURL.Query() {
		if slices.Contains(deprecatedKeys, strings.ToLower(key)) {
			return key
		}
	}

	return ""
}

// sendRecovering sends a message and reports a panic instead of crashing.
//
// Parameters:
//   - service: the service to send through.
//   - params: the send params, or nil.
//
// Returns:
//   - sendOutcome: the send's error, or its panic message.
func sendRecovering(service types.Service, params *types.Params) sendOutcome {
	var outcome sendOutcome

	outcome.panicMsg = recovering(func() { outcome.err = service.Send("contract message", params) })

	return outcome
}

// recovering calls fn and reports a panic instead of crashing.
//
// Parameters:
//   - fn: the call to make.
//
// Returns:
//   - string: a description of the panic, or empty when fn returned.
func recovering(fn func()) (panicMsg string) { //nolint:nonamedreturns // Recover sets the panic description.
	defer func() {
		if r := recover(); r != nil {
			panicMsg = fmt.Sprintf("panicked: %v", r)
		}
	}()

	fn()

	return ""
}

// newEnv creates the injected dependencies for one case. The HTTP client answers
// every request with the fixture's response, or fails like net/http with a
// *url.Error carrying the full request URL when failTransport is set.
func newEnv(t *testing.T, fx *fixture, failTransport bool) *env {
	t.Helper()

	logs := &syncBuffer{}

	e := &env{
		fx:     fx,
		client: mockTypes.NewMockHTTPClient(t),
		logs:   logs,
		logger: log.New(logs, "", 0),
		stop:   t.Context().Done(),
	}

	answer := respond(fx, failTransport)

	e.client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		if err := e.holdIfMarked(req.Context()); err != nil {
			return nil, err
		}

		if e.recordSent {
			e.record(req)
		}

		return answer(req)
	}).Maybe()

	return e
}

// respond returns the injected client's behavior for a fixture.
func respond(fx *fixture, failTransport bool) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			_, _ = io.Copy(io.Discard, req.Body)
			_ = req.Body.Close()
		}

		if failTransport {
			return nil, &url.Error{Op: req.Method, URL: req.URL.String(), Err: errTransport}
		}

		status := fx.status
		if status == 0 {
			status = http.StatusOK
		}

		body := fx.body
		if body == "" {
			body = "{}"
		}

		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{cmp.Or(fx.contentType, "application/json")}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

// checkLeaks sends through service, when it initialized, and reports a secret from
// the fixture that appears in the resulting error or the captured logs, as it is or
// in the base64 of HTTP Basic credentials.
//
// Parameters:
//   - service: the located service, or nil when initialization failed.
//   - initErr: the initialization error, if any.
//
// Returns:
//   - failure: a failSecretLeak or failPanic failure, or the zero value.
func (e *env) checkLeaks(service types.Service, initErr error) failure {
	err := initErr
	if err == nil {
		if result := e.send(service, nil); result.kind != failNone {
			return result
		}

		err = e.sendErr
	}

	output := e.logs.String()
	if err != nil {
		output += "\n" + err.Error()
	}

	for _, credentials := range basicCredentials.FindAllStringSubmatch(output, -1) {
		if decoded, err := base64.StdEncoding.DecodeString(credentials[1]); err == nil {
			output += "\n" + string(decoded)
		}
	}

	for _, secret := range e.fx.secrets {
		if strings.Contains(output, secret) {
			return fail(failSecretLeak, "secret %q leaked into errors or logs", secret)
		}
	}

	return failure{}
}

// dial is the injected DialContext. It records and refuses every dial, and counts
// the dials whose context carries [contextMarker] for this fixture.
//
// Parameters:
//   - ctx: the dial's context.
//
// Returns:
//   - net.Conn: always nil.
//   - error: errDial, or the error from [env.holdIfMarked] when the dial was held.
func (e *env) dial(ctx context.Context, _, address string) (net.Conn, error) {
	e.dials.Add(1)

	e.dialMu.Lock()
	e.dialed = append(e.dialed, address)
	e.dialMu.Unlock()

	if ctx.Value(contextMarker{}) == e.fx.scheme {
		e.markedDials.Add(1)
	}

	if err := e.holdIfMarked(ctx); err != nil {
		return nil, err
	}

	return nil, errDial
}

// isDNSQuery reports whether a dial is a DNS query, such as an XMPP SRV
// lookup sends through the injected dialer. The resolver gives each query its
// own timeout of 5 seconds by default. That timeout falls within the send's
// deadline, so the deadline checks judge only the other dials.
//
// Parameters:
//   - address: the dialed address.
//
// Returns:
//   - bool: true for a dial to port 53.
func isDNSQuery(address string) bool {
	_, port, err := net.SplitHostPort(address)

	return err == nil && port == "53"
}

// holdIfMarked waits until ctx ends when holdMarked is set and ctx carries
// [contextMarker] for this fixture, and counts the wait in canceledOps when ctx
// ended by cancellation. A wait that outlasts the test ends with the test and is
// not counted.
//
// Parameters:
//   - ctx: the request or dial context.
//
// Returns:
//   - error: nil when the operation was not held, ctx's error when ctx ended, or
//     errHoldReleased when the test ended first.
func (e *env) holdIfMarked(ctx context.Context) error {
	if !e.holdMarked || ctx.Value(contextMarker{}) != e.fx.scheme {
		return nil
	}

	select {
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			e.canceledOps.Add(1)
		}

		return ctx.Err()
	case <-e.stop:
		return errHoldReleased
	}
}

// httpCalls returns how many requests reached the injected client.
func (e *env) httpCalls() int { return len(e.client.Calls) }

func (e *env) ioCount() int { return e.httpCalls() + int(e.dials.Load()) }

// locate builds the service through the router, so injection follows the same
// path consumers use.
func (e *env) locate(t *testing.T) (types.Service, error) {
	t.Helper()

	return e.locateWith(t, types.SenderOptions{HTTPClient: e.client, DialContext: e.dial})
}

// locateConfigOnly builds the service as a zero value with only the config
// Initialize read from the fixture URL, without calling Initialize on it. The
// service gets the injected client and dialer where it takes them, as a caller
// building it in code would set them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - types.Service: the service built with only its config.
//   - error: the error from building the initialized service, or nil.
func (e *env) locateConfigOnly(t *testing.T) (types.Service, error) {
	t.Helper()

	located, err := e.locate(t)
	if err != nil {
		return nil, err
	}

	service, ok := reflect.TypeAssert[types.Service](reflect.New(reflect.TypeOf(located).Elem()))
	require.True(t, ok, "%T is not a service", located)

	locatedField, hasConfig := configField(located)
	require.True(t, hasConfig, "%T has no Config pointer field", located)

	field, _ := configField(service)
	field.Set(locatedField)

	if setter, takesClient := service.(types.HTTPClientSetter); takesClient {
		setter.SetHTTPClient(e.client)
	}

	if setter, takesDialer := service.(types.DialContextSetter); takesDialer {
		setter.SetDialContext(e.dial)
	}

	if closer, ok := service.(io.Closer); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}

	return service, nil
}

// locateWith builds the service through the router with the given options. A
// service that holds a connection is closed when the test ends, as consumers do.
func (e *env) locateWith(t *testing.T, opts types.SenderOptions) (types.Service, error) {
	t.Helper()

	serviceRouter, err := router.NewWithOptions(e.logger, opts)
	if err != nil {
		t.Fatalf("creating router: %v", err)
	}

	service, err := serviceRouter.Locate(e.fx.url)
	if err != nil {
		return nil, fmt.Errorf("locating service: %w", err)
	}

	if closer, ok := service.(io.Closer); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}

	return service, nil
}

// locateWithDefaultClient builds the service through the router without injecting
// an HTTP client, so the service uses its own default client.
func (e *env) locateWithDefaultClient(t *testing.T) (types.Service, error) {
	t.Helper()

	return e.locateWith(t, types.SenderOptions{DialContext: e.dial})
}

// record adds a request to sent as its method, URL, headers sorted by name, and
// body.
//
// It replaces the request's body with a copy, so the answer can still drain it.
//
// Parameters:
//   - req: a request through the injected client.
func (e *env) record(req *http.Request) {
	var body []byte

	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(body))
	}

	var text strings.Builder

	text.WriteString(req.Method + " " + req.URL.String() + "\n")

	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		text.WriteString(name + ": " + strings.Join(req.Header[name], ", ") + "\n")
	}

	text.Write(body)

	e.sentMu.Lock()
	e.sent = append(e.sent, text.String())
	e.sentMu.Unlock()
}

// send sends a message and returns a failPanic failure if Send panicked.
func (e *env) send(service types.Service, params *types.Params) failure {
	e.trySend(service, params)

	if e.panicMsg != "" {
		return fail(failPanic, "%s", e.panicMsg)
	}

	return failure{}
}

// sendRecorded sends a message and records what the send did.
//
// Parameters:
//   - service: the service to send through.
//   - params: the send params, or nil.
//
// Returns:
//   - variantSend: what the send did, or nothing when Send panicked.
//   - failure: a failPanic failure, or none.
func (e *env) sendRecorded(service types.Service, params *types.Params) (variantSend, failure) {
	defaultBefore, lookupBefore := defaultTransportHits.Load(), lookupHits.Load()

	if result := e.send(service, params); result.kind != failNone {
		return variantSend{}, result
	}

	send := variantSend{
		err: e.sendErr,
		requests: int64(e.httpCalls()) +
			defaultTransportHits.Load() - defaultBefore +
			lookupHits.Load() - lookupBefore,
		dials: e.dials.Load(),
	}

	e.sentMu.Lock()
	send.sent = e.sent
	e.sentMu.Unlock()

	for i := range e.client.Calls {
		if req, ok := e.client.Calls[i].Arguments.Get(0).(*http.Request); ok {
			send.endpoints = append(send.endpoints, req.URL.Scheme+"://"+req.URL.Host+req.URL.Path)
			send.urls = append(send.urls, req.URL)
		}
	}

	e.dialMu.Lock()
	send.endpoints = append(send.endpoints, slices.Compact(slices.Sorted(slices.Values(e.dialed)))...)
	e.dialMu.Unlock()

	return send, failure{}
}

// trySend sends a message, recording its error and any panic in the env.
//
// Parameters:
//   - service: the service to send through.
//   - params: the send params, or nil.
func (e *env) trySend(service types.Service, params *types.Params) {
	e.panicMsg = recovering(func() { e.sendErr = service.Send("contract message", params) })
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Do calls f with the request.
//
// Parameters:
//   - req: the request to send.
//
// Returns:
//   - *http.Response: f's response.
//   - error: f's error.
func (f httpClientFunc) Do(req *http.Request) (*http.Response, error) { return f(req) }

// Enabled reports true for every level.
//
// Returns:
//   - bool: always true.
func (logFunc) Enabled(context.Context, slog.Level) bool { return true }

// Handle passes the record's message to f.
//
// Parameters:
//   - record: the warning's record.
//
// Returns:
//   - error: always nil.
//
//nolint:gocritic // slog.Handler defines Handle with a Record value.
func (f logFunc) Handle(_ context.Context, record slog.Record) error {
	f(record.Message)

	return nil
}

// Slog returns a slog logger with f as its handler.
//
// Returns:
//   - *slog.Logger: the logger.
func (f logFunc) Slog() *slog.Logger { return slog.New(f) }

// WithAttrs returns f. The warnings add no attributes to the handler.
//
// Returns:
//   - slog.Handler: f.
func (f logFunc) WithAttrs([]slog.Attr) slog.Handler { return f }

// WithGroup returns f. The warnings add no groups to the handler.
//
// Returns:
//   - slog.Handler: f.
func (f logFunc) WithGroup(string) slog.Handler { return f }

// Read fills p with spaces.
//
// Parameters:
//   - p: the buffer to fill.
//
// Returns:
//   - int: the length of p.
//   - error: always nil.
func (spaceReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}

	return len(p), nil
}

// Read reads from the body's content and counts the bytes.
//
// Parameters:
//   - p: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: the content's error, such as [io.EOF] at its end.
func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	b.read.Add(int64(n))

	return n, err
}

// Close records that the body was closed and whether it was read to its end.
//
// Returns:
//   - error: always nil.
func (b *endTrackedBody) Close() error {
	b.drainedAtClose.Store(b.r.Len() == 0)
	b.closed.Store(true)

	return nil
}

// Read reads from the body's content.
//
// Parameters:
//   - p: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: [io.EOF] at the end of the content.
func (b *endTrackedBody) Read(p []byte) (int, error) {
	return b.r.Read(p)
}
