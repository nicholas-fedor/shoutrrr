package serviceurl

import (
	"net/url"
	"testing"
)

// BenchmarkValidateHostName measures checking a hostname that a config keeps
// apart from its port, as each send of such a service does.
//
// A hostname and an IPv4 address are the usual hosts, so they must not
// allocate.
func BenchmarkValidateHostName(b *testing.B) {
	// hosts lists a hostname, an IPv4 address, and an IPv6 address.
	hosts := []struct {
		name string
		host string
	}{
		{name: "hostname", host: "rocketchat.example.com"},
		{name: "ipv4", host: "192.0.2.1"},
		{name: "ipv6", host: "2001:db8::1"},
	}

	for _, tc := range hosts {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if err := ValidateHostName(tc.host); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkSplitHost measures splitting the Host of a URL into its hostname
// and port, as each send of a service that keeps them together does.
func BenchmarkSplitHost(b *testing.B) {
	// hosts lists a hostname with a port and a hostname alone.
	hosts := []struct {
		name    string
		urlHost string
	}{
		{name: "hostname port", urlHost: "ntfy.example.com:8443"},
		{name: "hostname", urlHost: "ntfy.example.com"},
	}

	for _, tc := range hosts {
		serviceURL := &url.URL{Host: tc.urlHost}

		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, _, err := SplitHost(serviceURL); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkJoinHostPortNumber measures writing a host and a port number as a
// URL host, as services do for their request URLs on every send.
func BenchmarkJoinHostPortNumber(b *testing.B) {
	// hosts lists a hostname and an IPv6 address, each with a port.
	hosts := []struct {
		name string
		host string
		port int
	}{
		{name: "hostname port", host: "api.example.com", port: 8080},
		{name: "ipv6 port", host: "2001:db8::1", port: 443},
	}

	for _, tc := range hosts {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				JoinHostPortNumber(tc.host, tc.port)
			}
		})
	}
}

// BenchmarkJoinEscapedPath measures writing values as URL path segments, as
// services build their request URLs on every send.
//
// Values that need no escape are the usual case. Their path must be one
// string.
func BenchmarkJoinEscapedPath(b *testing.B) {
	// paths lists values that need no escape and values where one does.
	paths := []struct {
		name   string
		values []string
	}{
		{name: "no escapes", values: []string{"api", "v1", "webhooks", "1234567890123456789", "token"}},
		{name: "last value escaped", values: []string{"api", "v1", "webhooks", "1234567890123456789", "to/ken"}},
		{name: "first value escaped", values: []string{"+1 555 0100", "+18005550101", "+18005550102"}},
	}

	for _, tc := range paths {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				JoinEscapedPath(tc.values)
			}
		})
	}
}
