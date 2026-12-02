package gotify

import (
	"net/url"
	"strings"
)

// messageURL returns the message endpoint of the config's Gotify server.
//
// The endpoint uses HTTPS unless TLS is disabled. It carries the token in its
// query unless the token goes in a header.
//
// Returns:
//   - string: the message endpoint URL.
func (c *Config) messageURL() string {
	scheme := "https"
	if c.DisableTLS {
		scheme = "http"
	}

	apiURL := &url.URL{
		Scheme: scheme,
		Host:   c.Host,
		Path:   strings.TrimSuffix(c.Path, "/") + "/message",
	}

	if !c.UseHeader {
		apiURL.RawQuery = "token=" + url.QueryEscape(c.Token)
	}

	return apiURL.String()
}
