package gotify

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// TestExtrasParam verifies that the extras param is found in any case and
// returned under its own spelling, and that params without one give the plain
// key with no value.
func TestExtrasParam(t *testing.T) {
	t.Parallel()

	// tests lists params with the key and value each should give.
	tests := []struct {
		params    *types.Params
		name      string
		wantKey   string
		wantValue string
	}{
		{name: "no params", wantKey: "extras"},
		{name: "no extras param", params: &types.Params{"title": "Backup"}, wantKey: "extras"},
		{name: "lower case", params: &types.Params{"title": "Backup", "extras": "{}"}, wantKey: "extras", wantValue: "{}"},
		{name: "mixed case", params: &types.Params{"title": "Backup", "Extras": "{}"}, wantKey: "Extras", wantValue: "{}"},
		{name: "look-alike letter", params: &types.Params{"extra\u017f": "{}"}, wantKey: "extras"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key, value := extrasParam(tt.params)

			assert.Equal(t, tt.wantKey, key)
			assert.Equal(t, tt.wantValue, value)
		})
	}
}

// TestParseExtras verifies that extras from the param replace the configured
// extras, that an empty or null param leaves the configured extras, and that a
// param that is not a JSON object is rejected.
func TestParseExtras(t *testing.T) {
	t.Parallel()

	configured := Extras{"client::display": map[string]any{"contentType": "text/plain"}}

	// tests lists param values with the extras each should produce.
	tests := []struct {
		want  Extras
		name  string
		param string
	}{
		{
			name:  "param extras",
			param: `{"client::display":{"contentType":"text/markdown"}}`,
			want:  Extras{"client::display": map[string]any{"contentType": "text/markdown"}},
		},
		{name: "param extras with a repeated key keep the last", param: `{"a":1,"a":"x"}`, want: Extras{"a": "x"}},
		{name: "empty object", param: "{}", want: Extras{}},
		{name: "empty param", param: "", want: configured},
		{name: "null param", param: "null", want: configured},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			extras, err := parseExtras(tt.param, configured)

			require.NoError(t, err)
			assert.Equal(t, tt.want, extras)
		})
	}

	for _, invalid := range []string{"{invalid", `["a"]`} {
		t.Run(invalid, func(t *testing.T) {
			t.Parallel()

			_, err := parseExtras(invalid, configured)

			require.ErrorIs(t, err, ErrExtrasUnmarshalFailed)
		})
	}
}
