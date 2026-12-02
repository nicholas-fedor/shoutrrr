package gotify

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// TestParseExtras verifies that extras from the params replace the config's
// extras, that missing or empty param extras leave the config's extras, and
// that param extras that are not a JSON object are rejected.
func TestParseExtras(t *testing.T) {
	t.Parallel()

	configExtras := map[string]any{"client::display": map[string]any{"contentType": "text/plain"}}

	// tests lists params with the extras each should produce.
	tests := []struct {
		params *types.Params
		want   map[string]any
		name   string
	}{
		{
			name:   "param extras",
			params: &types.Params{"extras": `{"client::display":{"contentType":"text/markdown"}}`},
			want:   map[string]any{"client::display": map[string]any{"contentType": "text/markdown"}},
		},
		{
			name:   "param extras with a repeated key keep the last",
			params: &types.Params{"extras": `{"a":1,"a":"x"}`},
			want:   map[string]any{"a": "x"},
		},
		{name: "no params", want: configExtras},
		{name: "no extras param", params: &types.Params{"title": "Backup"}, want: configExtras},
		{name: "empty extras param", params: &types.Params{"extras": ""}, want: configExtras},
		{name: "null extras param", params: &types.Params{"extras": "null"}, want: configExtras},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			extras, err := parseExtras(tt.params, &Config{Extras: configExtras})

			require.NoError(t, err)
			assert.Equal(t, tt.want, extras)
		})
	}

	for _, invalid := range []string{"{invalid", `["a"]`} {
		t.Run(invalid, func(t *testing.T) {
			t.Parallel()

			_, err := parseExtras(&types.Params{"extras": invalid}, &Config{Extras: configExtras})

			require.ErrorIs(t, err, ErrExtrasUnmarshalFailed)
		})
	}
}
