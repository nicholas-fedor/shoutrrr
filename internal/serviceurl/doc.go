// Package serviceurl holds the rules for reading and writing service URLs. It
// covers these parts.
//
//   - Hosts and ports, with IPv6 addresses in brackets.
//   - Hosts that carry a token, such as an API key.
//   - Path segments that carry config values, escaped one per segment.
//   - Queries, with a malformed escape or a semicolon reported as an error.
//   - User info from an optional user and password.
package serviceurl
