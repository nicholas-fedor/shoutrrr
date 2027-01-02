package main

import (
	"encoding/json/v2"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// exampleURLs maps each registered scheme to a URL its service reads.
var exampleURLs = map[string]string{
	"bark":          "bark://:DEVICEKEY@bark.example.com",
	"discord":       "discord://token@123456789",
	"fluxer":        "fluxer://chat.example.com/api/webhooks/1447000000000000001/token",
	"generic":       "generic://user:password@192.168.1.100:8123/api/a%2Fb?@Authorization=Bearer+token&$context=backup&room=ops&title=Alert",
	"googlechat":    "googlechat://chat.googleapis.com/v1/spaces/example/messages?key=abc&token=xyz",
	"gotify":        "gotify://gotify.example.com/AzyoeNS.D4iJLVa?extras=%7B%22client%3A%3Adisplay%22%3A%7B%22contentType%22%3A%22text%2Fmarkdown%22%7D%7D",
	"hangouts":      "hangouts://chat.googleapis.com/v1/spaces/example/messages?key=abc&token=xyz",
	"healthchecks":  "healthchecks://hc.example.com/ping/7ea17c4e-c5a1-4b0d-9e55-0c0ffee0c4ec",
	"homeassistant": "homeassistant://token@ha.example.com",
	"ifttt":         "ifttt://WebhookID?events=event1",
	"join":          "join://:apikey@join/?devices=device",
	"lark":          "lark://open.larksuite.com/token?secret=sign",
	"logger":        "logger://",
	"matrix":        "matrix://:token@matrix.example.com/?rooms=!ops:example.com",
	"mattermost":    "mattermost://mattermost.example.com/token/channel",
	"mqtt":          "mqtt://broker.example.com/topic",
	"mqtts":         "mqtts://user:password@broker.example.com:8883/topic",
	"notifiarr":     "notifiarr://api.example.com/api/v1/notification/trigger/apikey",
	"ntfy":          "ntfy://ntfy.sh/mytopic",
	"opsgenie":      "opsgenie://api.opsgenie.com/apikey?responders=user:dummy",
	"pagerduty":     "pagerduty://events.pagerduty.com/5ec7e75ec7e75ec7e75ec7e75ec7e700",
	"pushbullet":    "pushbullet://tokentokentokentokentokentokentoke/device1",
	"pushover":      "pushover://Token:apptoken@userkey?devices=phone&encryptionkey=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	"rocketchat":    "rocketchat://rocketchat.example.com/tokenA/tokenB/channel",
	"signal":        "signal://user:password@signal.example.com:8080/+15551234567/+15559876543",
	"signalgrid":    "signalgrid://clientkey@channel",
	"slack":         "slack://AAAAAAAAA/BBBBBBBBB/xxxxxxxxxxxxxxxxxxxxxxxx",
	"smtp":          "smtp://user:password@mail.example.com:587/?from=from@example.com&to=to@example.com",
	"teams":         "teams://?host=https%3A%2F%2Fdefault0123.environment.api.powerplatform.com%3A443%2Fpowerautomate%2Fautomations%2Fdirect%2Fworkflows%2F00000000000000000000000000000000%2Ftriggers%2Fmanual%2Fpaths%2Finvoke%3Fapi-version%3D1%26sp%3D%252Ftriggers%252Fmanual%252Frun%26sv%3D1.0%26sig%3Dsignature",
	"telegram":      "telegram://123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11@telegram?chats=123456",
	"twilio":        "twilio://ACaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:token@+15551234567/+15559876543",
	"watchgoose":    "watchgoose://pingkey/check?create=yes",
	"wecom":         "wecom://key",
	"xmpp":          "xmpp://user:password@xmpp.example.com/?to=bob@example.com",
	"xmpps":         "xmpps://user:password@xmpp.example.com/?to=bob@example.com",
	"zulip":         "zulip://bot-mail:bot-key@zulip.example.com?stream=foo&topic=bar",
}

// TestAllServicesHaveSchema verifies that every registered service produces a
// valid config schema.
//
// The services come from the router, so a new service is covered without a
// change here.
func TestAllServicesHaveSchema(t *testing.T) {
	t.Parallel()

	r := router.ServiceRouter{}
	schemes := r.ListServices()

	if len(schemes) == 0 {
		t.Fatal("no services registered in serviceMap")
	}

	for _, scheme := range schemes {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			result := configSchemaJSON(scheme)

			var errResp errorResult
			if err := json.Unmarshal([]byte(result), &errResp); err == nil && errResp.Error != "" {
				t.Fatalf("configSchemaJSON(%q) returned error: %s", scheme, errResp.Error)
			}

			var schema configSchema
			if err := json.Unmarshal([]byte(result), &schema); err != nil {
				t.Fatalf("failed to unmarshal schema for %q: %v\nJSON: %s", scheme, err, result)
			}

			if schema.Service != scheme {
				t.Errorf("service mismatch: got %q, want %q", schema.Service, scheme)
			}

			// The schema is encoded again and must decode once more.
			roundTrip, err := json.Marshal(schema)
			if err != nil {
				t.Fatalf("failed to re-marshal schema for %q: %v", scheme, err)
			}

			var reDecoded configSchema
			if err := json.Unmarshal(roundTrip, &reDecoded); err != nil {
				t.Fatalf("failed to unmarshal round-trip JSON for %q: %v\nJSON: %s", scheme, err, string(roundTrip))
			}

			if reDecoded.Service != schema.Service {
				t.Errorf("round-trip service mismatch: got %q, want %q", reDecoded.Service, schema.Service)
			}
		})
	}
}

// TestAllServicesGenerateDefaultURL verifies that every service returns at least
// a scheme URL (e.g., "discord://") when called with empty config.
func TestAllServicesGenerateDefaultURL(t *testing.T) {
	t.Parallel()

	r := router.ServiceRouter{}
	schemes := r.ListServices()

	for _, scheme := range schemes {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			result := generateURLString(scheme, "{}")

			var errResp errorResult
			if err := json.Unmarshal([]byte(result), &errResp); err == nil && errResp.Error != "" {
				t.Fatalf("generateURLString(%q, {}) returned error: %s", scheme, errResp.Error)
			}

			var parsed map[string]string
			if err := json.Unmarshal([]byte(result), &parsed); err != nil {
				t.Fatalf("generateURLString(%q, {}) returned invalid JSON: %s", scheme, result)
			}

			url, ok := parsed["url"]
			if !ok {
				t.Fatalf("generateURLString(%q, {}) missing 'url' key: %s", scheme, result)
			}

			// Verify URL starts with the scheme.
			// Some services return "scheme:" (without "//") when fields are empty.
			//
			// aliasMap maps scheme aliases to their canonical scheme names.
			// This must be kept in sync with the router's internal alias logic;
			// if new aliases are added to the router (scheme → canonical scheme),
			// they must be added here so checkScheme resolves to the correct
			// canonical scheme for the prefix assertion below.
			// A zero MQTT config uses TLS, so both MQTT schemes write mqtts.
			aliasMap := map[string]string{
				"hangouts": "googlechat",
				"mqtt":     "mqtts",
			}

			// checkScheme is the canonical scheme used for the URL prefix check.
			// Aliased schemes resolve to their canonical form via aliasMap.
			checkScheme := scheme
			if alias, ok := aliasMap[scheme]; ok {
				checkScheme = alias
			}

			if !strings.HasPrefix(url, checkScheme+":") {
				t.Errorf("generateURLString(%q, {}) = %q, want prefix %q", scheme, url, checkScheme+":")
			}
		})
	}
}

// TestAliasMapConsistency validates that the hardcoded aliasMap in
// TestAllServicesGenerateDefaultURL stays in sync with actual URL generation.
// For each alias → canonical entry it generates URLs for both and asserts the
// "url" fields match, failing if router alias mappings drift.
func TestAliasMapConsistency(t *testing.T) {
	t.Parallel()

	// A zero MQTT config uses TLS, so both MQTT schemes write mqtts.
	aliasMap := map[string]string{
		"hangouts": "googlechat",
		"mqtt":     "mqtts",
	}

	for alias, canonical := range aliasMap {
		t.Run(alias+"->"+canonical, func(t *testing.T) {
			t.Parallel()

			aliasResult := generateURLString(alias, "{}")
			canonicalResult := generateURLString(canonical, "{}")

			var aliasParsed map[string]string
			if err := json.Unmarshal([]byte(aliasResult), &aliasParsed); err != nil {
				t.Fatalf("failed to unmarshal alias %q result: %v", alias, err)
			}

			if aliasErr, ok := aliasParsed["error"]; ok {
				t.Fatalf("generateURLString(%q, {}) returned error: %s", alias, aliasErr)
			}

			if _, ok := aliasParsed["url"]; !ok {
				t.Fatalf("generateURLString(%q, {}) missing 'url' key: %s", alias, aliasResult)
			}

			var canonicalParsed map[string]string
			if err := json.Unmarshal([]byte(canonicalResult), &canonicalParsed); err != nil {
				t.Fatalf("failed to unmarshal canonical %q result: %v", canonical, err)
			}

			if canonicalErr, ok := canonicalParsed["error"]; ok {
				t.Fatalf("generateURLString(%q, {}) returned error: %s", canonical, canonicalErr)
			}

			if _, ok := canonicalParsed["url"]; !ok {
				t.Fatalf("generateURLString(%q, {}) missing 'url' key: %s", canonical, canonicalResult)
			}

			if aliasParsed["url"] != canonicalParsed["url"] {
				t.Errorf("alias %q generated URL %q, want %q (same as canonical %q)",
					alias, aliasParsed["url"], canonicalParsed["url"], canonical)
			}
		})
	}
}

// TestAllServicesValidateURL verifies that validating a bare URL gives a
// well-formed result for every registered service.
//
// Whether a bare "scheme://" URL is valid is each service's own rule, so the
// result may go either way. It must be {"valid":true} or an errorResult with a
// message.
func TestAllServicesValidateURL(t *testing.T) {
	t.Parallel()

	r := router.ServiceRouter{}

	for _, scheme := range r.ListServices() {
		rawURL := scheme + "://"

		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			result := validateURLString(rawURL)

			var outcome struct {
				Error string `json:"error"`
				Valid bool   `json:"valid"`
			}

			require.NoError(t, json.Unmarshal([]byte(result), &outcome), result)

			if outcome.Valid {
				assert.JSONEq(t, `{"valid":true}`, result)
			} else {
				assert.NotEmpty(t, outcome.Error, result)
			}
		})
	}
}

// TestGetServicesSerialization verifies the services list serializes to valid JSON.
func TestGetServicesSerialization(t *testing.T) {
	t.Parallel()

	jsonStr := listServicesJSON()

	var schemes []string
	if err := json.Unmarshal([]byte(jsonStr), &schemes); err != nil {
		t.Fatalf("failed to unmarshal services list: %v", err)
	}

	if len(schemes) == 0 {
		t.Error("services list is empty")
	}
}

// TestParseURL verifies URL parsing for services with known formats.
func TestParseURL(t *testing.T) {
	t.Parallel()

	for scheme, rawURL := range exampleURLs {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			result := parseURLString(rawURL)

			var errResp errorResult
			if err := json.Unmarshal([]byte(result), &errResp); err == nil && errResp.Error != "" {
				t.Fatalf("parseURLString(%q) returned error: %s", rawURL, errResp.Error)
			}

			var parsed parseResult
			if err := json.Unmarshal([]byte(result), &parsed); err != nil {
				t.Fatalf("failed to unmarshal parse result: %v", err)
			}

			if parsed.Service != scheme {
				t.Errorf("service mismatch: got %q, want %q", parsed.Service, scheme)
			}
		})
	}
}

// TestValidateURL verifies URL validation for known good URLs.
func TestValidateURL(t *testing.T) {
	t.Parallel()

	for scheme, rawURL := range exampleURLs {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			result := validateURLString(rawURL)

			var valid map[string]bool
			if err := json.Unmarshal([]byte(result), &valid); err != nil {
				t.Fatalf("failed to unmarshal validation result: %v", err)
			}

			if !valid["valid"] {
				t.Errorf("expected valid=true for %q", rawURL)
			}
		})
	}
}

// TestGenerateURL verifies URL generation for services.
func TestGenerateURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		scheme   string
		config   string
		wantErr  bool
		contains string
	}{
		{
			name:     "discord basic",
			scheme:   "discord",
			config:   `{"WebhookID":"123456789","Token":"mytoken"}`,
			contains: "discord://",
		},
		{
			name:     "ntfy basic",
			scheme:   "ntfy",
			config:   `{"Host":"ntfy.sh","Topic":"mytopic"}`,
			contains: "ntfy://",
		},
		{
			name:     "generic with webhook",
			scheme:   "generic",
			config:   `{"WebhookURL":"192.168.1.100:8123/api/webhook/abc123"}`,
			contains: "generic://",
		},
		{
			name:    "invalid service",
			scheme:  "nonexistent",
			config:  `{}`,
			wantErr: true,
		},
		{
			name:    "invalid JSON",
			scheme:  "discord",
			config:  "not-json",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := generateURLString(tt.scheme, tt.config)

			var errResp errorResult
			if err := json.Unmarshal([]byte(result), &errResp); err == nil && errResp.Error != "" {
				if !tt.wantErr {
					t.Fatalf("unexpected error: %s", errResp.Error)
				}

				return
			}

			if tt.wantErr {
				t.Fatal("expected error but got success")
			}

			var parsed map[string]string
			if err := json.Unmarshal([]byte(result), &parsed); err != nil {
				t.Fatalf("failed to unmarshal result: %v", err)
			}

			if tt.contains != "" && !strings.Contains(parsed["url"], tt.contains) {
				t.Errorf("expected URL to contain %q, got %q", tt.contains, parsed["url"])
			}
		})
	}
}

// TestGenerateURLKeepsValues verifies that the config values of each example URL
// generate the URL that the service itself writes for its config, secrets
// included. The playground shows that URL for people to send with.
//
// The schemes come from the router, so a new scheme fails until it has an
// example URL.
func TestGenerateURLKeepsValues(t *testing.T) {
	t.Parallel()

	r := router.ServiceRouter{}

	for _, scheme := range r.ListServices() {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			rawURL, ok := exampleURLs[scheme]
			require.True(t, ok, "exampleURLs has no URL for %s", scheme)

			var example parseResult
			require.NoError(t, json.Unmarshal([]byte(parseURLString(rawURL)), &example))
			require.Equal(t, scheme, example.Service)

			configJSON, err := json.Marshal(example.Config)
			require.NoError(t, err)

			var generated map[string]string
			require.NoError(t, json.Unmarshal([]byte(generateURLString(scheme, string(configJSON))), &generated))

			service, err := r.Locate(rawURL)
			require.NoError(t, err)

			assert.Equal(t, format.GetServiceConfig(service).GetURL().String(), generated["url"])
		})
	}
}

// TestGeneratedURLRejected verifies that checking a generated URL gives the
// service's reason for rejecting it. Generating the URL accepts the value, so
// the playground's page shows that reason below the URL.
func TestGeneratedURLRejected(t *testing.T) {
	t.Parallel()

	var generated map[string]string
	require.NoError(t, json.Unmarshal([]byte(
		generateURLString("pushover", `{"Token":"TOKEN","User":"USER","Priority":"9"}`),
	), &generated))
	require.Equal(t, "pushover://Token:TOKEN@USER?priority=9", generated["url"])

	var rejected errorResult
	require.NoError(t, json.Unmarshal([]byte(validateURLString(generated["url"])), &rejected))
	assert.Equal(t, "pushover: priority must be from -2 to 2: 9", rejected.Error)
}

// TestExtractScheme verifies URL scheme extraction.
func TestExtractScheme(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{"discord://token@webhook", "discord"},
		{"teams+https://example.com/path", "teams"},
		{"smtp://user:pass@host:587", "smtp"},
		{"ntfy://ntfy.sh/topic", "ntfy"},
		{"generic://192.168.1.100:8123/path", "generic"},
		{"invalid", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			got := extractScheme(tt.input)
			if got != tt.want {
				t.Errorf("extractScheme(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestGetServicesMatchesList verifies that the JSON services match the API.
func TestGetServicesMatchesList(t *testing.T) {
	t.Parallel()

	r := router.ServiceRouter{}
	expected := r.ListServices()

	jsonStr := listServicesJSON()

	var schemes []string
	if err := json.Unmarshal([]byte(jsonStr), &schemes); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(schemes) != len(expected) {
		t.Errorf("service count mismatch: got %d, want %d", len(schemes), len(expected))
	}

	// Sort both slices and compare contents to detect mismatches.
	sortedSchemes := make([]string, len(schemes))
	copy(sortedSchemes, schemes)
	sort.Strings(sortedSchemes)

	sortedExpected := make([]string, len(expected))
	copy(sortedExpected, expected)
	sort.Strings(sortedExpected)

	if !reflect.DeepEqual(sortedSchemes, sortedExpected) {
		t.Errorf("service contents mismatch:\n  got:  %v\n  want: %v", sortedSchemes, sortedExpected)
	}
}

// TestMarshalError verifies error serialization.
func TestMarshalError(t *testing.T) {
	t.Parallel()

	t.Run("nil error", func(t *testing.T) {
		t.Parallel()

		result := marshalError(nil)
		if !strings.Contains(result, "unknown error") {
			t.Errorf("expected 'unknown error' for nil, got: %s", result)
		}
	})

	t.Run("valid error", func(t *testing.T) {
		t.Parallel()

		result := marshalError(errors.New("test error"))
		if !strings.Contains(result, "test error") {
			t.Errorf("expected 'test error' in result, got: %s", result)
		}
	})
}

// TestMarshalErrorStr verifies string error serialization.
func TestMarshalErrorStr(t *testing.T) {
	t.Parallel()

	result := marshalErrorStr("something failed")
	if !strings.Contains(result, "something failed") {
		t.Errorf("expected error message in result, got: %s", result)
	}
}
