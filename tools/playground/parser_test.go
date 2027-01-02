//go:build js && wasm

package main

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseURLString verifies that a URL is read into its service and config
// values, including query values and a generic webhook URL, and that a URL
// the service rejects gives an error.
func TestParseURLString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		input           string
		wantService     string
		wantConfigKey   string
		wantConfigValue string
		wantContains    bool
		wantError       bool
	}{
		{
			name:        "parses discord URL",
			input:       "discord://token@123456789",
			wantService: "discord",
		},
		{
			name:        "parses ntfy URL",
			input:       "ntfy://ntfy.sh/mytopic",
			wantService: "ntfy",
		},
		{
			name:            "parses generic URL with webhook",
			input:           "generic://192.168.1.100:8123/api/webhook/abc123",
			wantService:     "generic",
			wantConfigKey:   "WebhookURL",
			wantConfigValue: "192.168.1.100",
			wantContains:    true,
		},
		{
			name:      "returns error for invalid URL",
			input:     "not-a-valid-url",
			wantError: true,
		},
		{
			name:            "handles URL with query parameters - color",
			input:           "discord://token@123456789?color=0x50D9ff&splitlines=Yes",
			wantService:     "discord",
			wantConfigKey:   "Color",
			wantConfigValue: "0x50d9ff",
		},
		{
			name:            "handles URL with query parameters - splitlines",
			input:           "discord://token@123456789?color=0x50D9ff&splitlines=Yes",
			wantService:     "discord",
			wantConfigKey:   "SplitLines",
			wantConfigValue: "Yes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := parseURLString(tt.input)

			if tt.wantError {
				var errResp errorResult

				err := json.Unmarshal([]byte(result), &errResp)
				require.NoError(t, err)
				assert.NotEmpty(t, errResp.Error)

				return
			}

			var parsed parseResult

			err := json.Unmarshal([]byte(result), &parsed)
			require.NoError(t, err)
			assert.Equal(t, tt.wantService, parsed.Service)

			if tt.wantConfigKey != "" {
				if tt.wantContains {
					assert.Contains(t, parsed.Config[tt.wantConfigKey], tt.wantConfigValue)
				} else {
					assert.Equal(t, tt.wantConfigValue, parsed.Config[tt.wantConfigKey])
				}
			} else {
				assert.NotEmpty(t, parsed.Config)
			}
		})
	}
}

// TestParseURLStringKeepsWebhookKeys verifies that a webhook query key that
// shares its name with a setting is read back escaped. Generating a URL from the
// values then keeps both the webhook's value and the setting's.
func TestParseURLStringKeepsWebhookKeys(t *testing.T) {
	t.Parallel()

	const rawURL = "generic://example.com/hook?__method=GET&__title=webhook&a=b&method=PUT&title=Alert"

	var parsed parseResult
	require.NoError(t, json.Unmarshal([]byte(parseURLString(rawURL)), &parsed))
	assert.Equal(t, "example.com/hook?__method=GET&__title=webhook&a=b", parsed.Config[webhookURLName])

	values, err := json.Marshal(parsed.Config)
	require.NoError(t, err)

	var generated struct {
		URL string `json:"url"`
	}
	require.NoError(t, json.Unmarshal([]byte(generateURLString("generic", string(values))), &generated))
	assert.Equal(t, rawURL, generated.URL)
}

// TestValidateURLString verifies that valid URLs pass and that an invalid URL
// or an unknown service gives an error.
func TestValidateURLString(t *testing.T) {
	t.Parallel()

	t.Run("returns valid for discord URL", func(t *testing.T) {
		t.Parallel()

		result := validateURLString("discord://token@123456789")

		var valid map[string]bool

		err := json.Unmarshal([]byte(result), &valid)
		require.NoError(t, err)
		assert.True(t, valid["valid"])
	})

	t.Run("returns valid for ntfy URL", func(t *testing.T) {
		t.Parallel()

		result := validateURLString("ntfy://ntfy.sh/mytopic")

		var valid map[string]bool

		err := json.Unmarshal([]byte(result), &valid)
		require.NoError(t, err)
		assert.True(t, valid["valid"])
	})

	t.Run("returns error for invalid URL", func(t *testing.T) {
		t.Parallel()

		result := validateURLString("not-valid")

		var errResp errorResult

		err := json.Unmarshal([]byte(result), &errResp)
		require.NoError(t, err)
		assert.NotEmpty(t, errResp.Error)
	})

	t.Run("returns error for unknown service", func(t *testing.T) {
		t.Parallel()

		result := validateURLString("unknown://something")

		var errResp errorResult

		err := json.Unmarshal([]byte(result), &errResp)
		require.NoError(t, err)
		assert.NotEmpty(t, errResp.Error)
	})
}
