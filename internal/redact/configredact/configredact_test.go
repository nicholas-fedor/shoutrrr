package configredact

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// testConfig is a config with sensitive fields of each kind that can hold a credential.
type testConfig struct {
	// Token is a sensitive string without a key.
	Token string `sensitive:"true"`
	// Password is a sensitive string with a key.
	Password string `key:"password" sensitive:"true"`
	// Prop is a sensitive value that writes itself as text.
	Prop testProp `key:"prop" sensitive:"true"`
	// Headers is a sensitive map.
	Headers map[string]string `key:"headers" sensitive:"true"`
	// Keys is a sensitive list.
	Keys []string `key:"keys" sensitive:"true"`
	// Host is not sensitive.
	Host string `key:"host"`
	// Hidden has the tag, but does not mark its field as sensitive.
	Hidden string `key:"hidden" sensitive:"false"`
}

// testProp is a config value that writes itself as text.
type testProp struct {
	// text is the value.
	text string
}

// GetPropValue returns the value.
//
// Returns:
//   - string: the value.
//   - error: always nil.
func (p *testProp) GetPropValue() (string, error) { return p.text, nil }

// SetFromProp sets the value.
//
// Parameters:
//   - text: the value.
//
// Returns:
//   - error: always nil.
func (p *testProp) SetFromProp(text string) error {
	p.text = text

	return nil
}

// Enums returns no enums, because the config has none.
//
// Returns:
//   - map[string]types.EnumFormatter: an empty map.
func (*testConfig) Enums() map[string]types.EnumFormatter { return map[string]types.EnumFormatter{} }

// GetURL returns an empty URL, which no test reads.
//
// Returns:
//   - *url.URL: the URL.
func (*testConfig) GetURL() *url.URL { return &url.URL{} }

// SetURL ignores the URL, because the tests set the fields.
//
// Returns:
//   - error: always nil.
func (*testConfig) SetURL(*url.URL) error { return nil }

// TestSecrets verifies that the values of sensitive fields are returned as the config
// holds them, that a map and a list give each value, and that other fields are left out.
func TestSecrets(t *testing.T) {
	t.Parallel()

	config := testConfig{
		Token:    " a\"b\\c%20\n",
		Password: "p",
		Prop:     testProp{text: "prop"},
		Headers:  map[string]string{"Authorization": "header"},
		Keys:     []string{"first", "second"},
		Host:     "example.com",
		Hidden:   "shown",
	}

	assert.ElementsMatch(t, []string{" a\"b\\c%20\n", "p", "prop", "header", "first", "second"}, Secrets(&config))
}

// TestSecretsUnset verifies that a config without credentials gives no text that could
// be removed from a server's words.
func TestSecretsUnset(t *testing.T) {
	t.Parallel()

	for _, secret := range Secrets(&testConfig{Host: "example.com"}) {
		assert.Empty(t, secret)
	}
}
