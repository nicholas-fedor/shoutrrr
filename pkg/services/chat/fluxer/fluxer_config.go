package fluxer

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// Config holds a Fluxer webhook and how its messages look.
type Config struct {
	// EnumlessConfig provides the empty enum set. No field is an enum.
	standard.EnumlessConfig

	// Host is the host of the Fluxer instance's API, with an optional port. It
	// is fluxer.com for the instance Fluxer runs.
	Host string `desc:"Host of the webhook URL, such as fluxer.com, with an optional port" url:"host,port"`
	// BasePath is the path of the instance's API, which comes before
	// /webhooks in the webhook URL. It is /api on most instances, and may end
	// with an API version such as /api/v1.
	BasePath string `desc:"Path before /webhooks in the webhook URL, such as /api" optional:"" url:"path1"`
	// WebhookID is the webhook's ID, a snowflake.
	WebhookID string `desc:"Webhook ID" url:"path3"`
	// Token is the webhook's token.
	Token string `desc:"Webhook token" sensitive:"true" url:"path4"`
	// Title is sent as the first line of the message.
	Title string `desc:"Title, sent as the first line of the message" key:"title" optional:""`
	// Username is shown as the sender of each message, in place of the
	// webhook's own name.
	Username string `desc:"Name shown for each message in place of the webhook's own" key:"username" optional:""`
	// Avatar is the URL of an image shown beside each message, in place of the
	// webhook's own avatar.
	Avatar string `desc:"URL of an avatar shown for each message in place of the webhook's own" key:"avatar" optional:""`
	// ThreadID is the ID of a thread in the webhook's channel. Messages are
	// posted in that thread.
	ThreadID string `desc:"ID of a thread in the webhook's channel to post in" key:"thread_id" optional:""`
	// DisableTLS sends over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the server's TLS certificate.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// Service identity.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "fluxer"
)

// Parts of a webhook URL.
const (
	// schemeHTTPS is the scheme of a request sent with TLS.
	schemeHTTPS = "https"
	// schemeHTTP is the scheme of a request sent without TLS.
	schemeHTTP = "http"
	// webhooksSegment is the path segment before a webhook's ID and token.
	webhooksSegment = "webhooks"
	// apiVersion is the API version a request names when the webhook URL
	// names none.
	apiVersion = "v1"
	// threadQuery starts the query that names the thread to post in.
	threadQuery = "thread_id="
	// webhookSegments is the number of path segments a webhook URL ends with:
	// webhooks, the ID, and the token.
	webhookSegments = 3
	// stackSegments is the number of path segments a URL is built from without
	// an allocation for the list.
	stackSegments = 8
)

// GetURL returns a URL representation of the current configuration.
//
// Returns:
//   - *url.URL: the service URL, which is the webhook URL with the service's
//     scheme.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	var stack [stackSegments]string

	path, rawPath := serviceurl.JoinEscapedPath(
		append(appendBasePath(stack[:0], c.BasePath), webhooksSegment, c.WebhookID, c.Token),
	)

	return &url.URL{
		Scheme:   Scheme,
		Host:     c.Host,
		Path:     path,
		RawPath:  rawPath,
		RawQuery: format.BuildQuery(&resolver),
	}
}

// SetURL replaces the configuration with the one a service URL holds. An option
// the URL leaves out takes its default.
//
// Parameters:
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: [ErrInvalidWebhookPath] for a path that does not end with
//     /webhooks, a webhook ID, and a token. An error wrapping
//     [serviceurl.ErrInvalidQuery] for a malformed query, a query parameter
//     error, or the error from the config's checks, such as [ErrHostMissing].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// postURL checks the configuration and returns the URL its messages are
// posted to.
//
// Reading a service URL and each send both run it. A config built in code
// then fails before a request, as its URL would when read.
//
// The request names the API version v1, under which Fluxer documents every
// path, unless the base path already ends with a version.
//
// Returns:
//   - string: the URL to post a message to.
//   - error: [ErrHostMissing], [ErrInvalidWebhookID], or [ErrInvalidThreadID].
//     An error wrapping [serviceurl.ErrInvalidHost] or
//     [serviceurl.ErrInvalidPort] for a host that a URL cannot hold. An error
//     wrapping [serviceurl.ErrInvalidPathSegment] for a token that is not one
//     path segment, or for a base path with a "." or ".." segment.
func (c *Config) postURL() (string, error) {
	// The config has no default host. Each Fluxer instance has its own.
	hostname, _, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return "", fmt.Errorf("host: %w", err)
	}

	if hostname == "" {
		return "", ErrHostMissing
	}

	if !isSnowflake(c.WebhookID) {
		return "", ErrInvalidWebhookID
	}

	if err := serviceurl.ValidatePathSegment(c.Token); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}

	if c.ThreadID != "" && !isSnowflake(c.ThreadID) {
		return "", ErrInvalidThreadID
	}

	if err := serviceurl.ValidatePathSegments(c.BasePath); err != nil {
		return "", fmt.Errorf("base path: %w", err)
	}

	var stack [stackSegments]string

	segments := appendBasePath(stack[:0], c.BasePath)
	if len(segments) == 0 || !isVersion(segments[len(segments)-1]) {
		segments = append(segments, apiVersion)
	}

	path, rawPath := serviceurl.JoinEscapedPath(append(segments, webhooksSegment, c.WebhookID, c.Token))

	target := url.URL{Scheme: schemeHTTPS, Host: c.Host, Path: path}
	if c.DisableTLS {
		target.Scheme = schemeHTTP
	}

	// A path that needs no escape is written as it is. The URL then skips the
	// check that an escaped path matches its path.
	if rawPath != path {
		target.RawPath = rawPath
	}

	// A snowflake holds only digits. The query therefore needs no escape.
	if c.ThreadID != "" {
		target.RawQuery = threadQuery + c.ThreadID
	}

	return target.String(), nil
}

// setURL replaces the configuration with the one a service URL holds.
//
// Parameters:
//   - resolver: the resolver that sets the config's fields from the query.
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: the error [Config.SetURL] documents.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// The escaped path is split. An escaped slash then stays inside its
	// segment. The first segment is the empty one before the leading slash.
	segments := serviceurl.SplitEscapedPath(serviceURL.EscapedPath())

	base := len(segments) - webhookSegments
	if base < 1 || segments[0] != "" || segments[base] != webhooksSegment {
		return ErrInvalidWebhookPath
	}

	// A slash inside a segment of the base path would split the segment once
	// the path is joined.
	for _, segment := range segments[1:base] {
		if strings.Contains(segment, "/") {
			return fmt.Errorf("base path: %w", serviceurl.ErrInvalidPathSegment)
		}
	}

	c.Host = serviceURL.Host
	c.BasePath = strings.Join(segments[1:base], "/")
	c.WebhookID, c.Token = segments[base+1], segments[base+2]

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	// The options start from their defaults. An option the URL leaves out
	// then keeps no value an earlier URL set.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	_, err = c.postURL()

	return err
}

// appendBasePath appends the segments of a base path to a list of path
// segments. Slashes around the base path add no segment.
//
// Parameters:
//   - segments: the list to append to.
//   - basePath: the base path, such as /api or api/v1.
//
// Returns:
//   - []string: the list with the base path's segments.
func appendBasePath(segments []string, basePath string) []string {
	basePath = strings.Trim(basePath, "/")
	if basePath == "" {
		return segments
	}

	for segment := range strings.SplitSeq(basePath, "/") {
		segments = append(segments, segment)
	}

	return segments
}

// isSnowflake reports whether id is a Fluxer snowflake, a number of up to 64
// bits written in decimal.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - bool: whether id is a snowflake.
func isSnowflake(id string) bool {
	_, err := strconv.ParseUint(id, 10, 64)

	return err == nil
}

// isVersion reports whether a path segment names an API version, as v1 does.
//
// Parameters:
//   - segment: the path segment.
//
// Returns:
//   - bool: whether the segment is the letter v followed by digits only.
func isVersion(segment string) bool {
	digits, found := strings.CutPrefix(segment, "v")
	if !found || digits == "" {
		return false
	}

	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}

	return true
}
