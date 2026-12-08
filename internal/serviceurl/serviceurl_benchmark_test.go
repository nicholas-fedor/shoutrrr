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

// BenchmarkSplitHost measures splitting a URL authority into its hostname
// and port, as each send of a service that keeps them together does.
func BenchmarkSplitHost(b *testing.B) {
	// authorities lists a hostname with a port and a hostname alone.
	authorities := []struct {
		name      string
		authority string
	}{
		{name: "hostname port", authority: "ntfy.example.com:8443"},
		{name: "hostname", authority: "ntfy.example.com"},
	}

	for _, tc := range authorities {
		serviceURL := &url.URL{Host: tc.authority}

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
