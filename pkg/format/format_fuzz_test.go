package format

import (
	"bytes"
	"html"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	nethtml "golang.org/x/net/html"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// fuzzConfig is a service config with a keyed field of each kind a service
// config can declare, each with a valid default.
type fuzzConfig struct {
	// Text is a string with an alias key and a deprecated key.
	Text string `default:"text" deprecatedkeys:"oldtext" key:"text,alias"`
	// Number is a decimal int.
	Number int `default:"0" key:"number"`
	// Hex is an int written in base 16.
	Hex int `base:"16" default:"0x10" key:"hex"`
	// Small is an int8.
	Small int8 `default:"0" key:"small"`
	// Byte is a uint8.
	Byte uint8 `default:"0" key:"byte"`
	// Unsigned is a uint written in base 16.
	Unsigned uint `base:"16" default:"0xff" key:"unsigned"`
	// Flag is a bool.
	Flag bool `default:"no" key:"flag"`
	// Timeout is a duration.
	Timeout time.Duration `default:"10s" key:"timeout"`
	// Level is an enum.
	Level int `default:"None" key:"level"`
	// List is a comma-separated string slice.
	List []string `default:"a,b" key:"list"`
	// Pipes is a string slice separated by pipes.
	Pipes []string `default:"a" key:"pipes" sep:"|"`
	// Labels is a map of strings.
	Labels map[string]string `default:"a:b" key:"labels"`
	// Counts is a map of ints.
	Counts map[string]int `default:"a:1" key:"counts"`
	// Prop is a config prop struct.
	Prop subPropStruct `default:"@x" key:"prop"`
	// Props is a slice of config prop structs.
	Props []subPropStruct `default:"@x" key:"props"`
}

// Enums returns the enum formatter of the Level field.
//
// Returns:
//   - map[string]types.EnumFormatter: the enum formatters by field name.
func (c *fuzzConfig) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{"Level": testEnum}
}

// GetURL returns an empty URL. The fuzz targets do not use it.
//
// Returns:
//   - *url.URL: an empty URL.
func (c *fuzzConfig) GetURL() *url.URL {
	return &url.URL{}
}

// SetURL ignores the URL. The fuzz targets do not use it.
//
// Parameters:
//   - *url.URL: unused.
//
// Returns:
//   - error: always nil.
func (c *fuzzConfig) SetURL(*url.URL) error {
	return nil
}

// FuzzPropKeyResolver checks that a value set through a key reads back in a form
// that sets the same value again, and that the config survives a round trip
// through [BuildQuery] and [SetConfigPropsFromQuery] into a config with default
// values. The fuzzer picks the key by index and supplies its value, and
// deprecated keys are among the keys. The seed corpus covers each field kind
// and a deprecated key with valid values, including hex prefixes, negative
// numbers, bool spellings, enum names in another case, and separators inside
// map and slice values, as well as invalid ones.
func FuzzPropKeyResolver(f *testing.F) {
	keyResolver := NewPropKeyResolver(&fuzzConfig{})
	keys := keyResolver.QueryFields()
	require.NotEmpty(f, keys, "the fuzz config has no keys")

	for _, seed := range []struct {
		key, value string
	}{
		{"text", "hello world"},
		{"alias", "a=b&c"},
		{"oldtext", "legacy"},
		{"number", "-42"},
		{"hex", "#ff"},
		{"hex", "-1a"},
		{"small", "-128"},
		{"byte", "0x100"},
		{"unsigned", "0xFFFFFFFF"},
		{"flag", "Yes"},
		{"timeout", "1h30m"},
		{"level", "foo"},
		{"list", "a,,b"},
		{"pipes", "a,b|c"},
		{"labels", "x:y:z,w:"},
		{"counts", "a:0x10,b:-3"},
		{"prop", "@value"},
		{"props", "@a,@b"},
	} {
		index := slices.Index(keys, seed.key)
		require.GreaterOrEqual(f, index, 0, "seed key %q is not a config key", seed.key)

		f.Add(uint8(index), seed.value)
	}

	f.Fuzz(func(t *testing.T, index uint8, value string) {
		config := &fuzzConfig{}
		resolver := NewPropKeyResolver(config)
		require.NoError(t, resolver.SetDefaultProps(config))

		key := keys[int(index)%len(keys)]
		if resolver.Set(key, value) != nil {
			return
		}

		got, err := resolver.Get(key)
		require.NoError(t, err)
		require.NoError(t, resolver.Set(key, got), "the value %q read back from %q does not set it again", got, key)

		again, err := resolver.Get(key)
		require.NoError(t, err)
		assert.Equal(t, got, again)

		query, err := url.ParseQuery(BuildQuery(&resolver))
		require.NoError(t, err)

		rebuilt := &fuzzConfig{}
		rebuiltResolver := NewPropKeyResolver(rebuilt)
		require.NoError(t, rebuiltResolver.SetDefaultProps(rebuilt))

		rest, err := SetConfigPropsFromQuery(&rebuiltResolver, query)
		require.NoError(t, err)
		assert.Empty(t, rest)

		for _, key := range keys {
			want, err := resolver.Get(key)
			require.NoError(t, err)

			got, err := rebuiltResolver.Get(key)
			require.NoError(t, err)
			assert.Equal(t, want, got, "key %q after the query round trip", key)
		}
	})
}

// FuzzHTMLToText checks the plain text that any input converts to as HTML.
//
// The text never starts or ends with a line break. Its length stays in
// proportion to the input, however deep the input nests lists, quotes, or
// links. Valid UTF-8 stays valid. Text without a tag converts as it does
// through the tokenizer. Text that is escaped as HTML converts back to itself
// with its whitespace collapsed, alone and inside an element, which checks the
// entity and whitespace rules against the standard library.
//
// The seed corpus covers each element the converter gives a rule to, tags
// without their end tags, stray end tags, deep nesting, and broken markup.
func FuzzHTMLToText(f *testing.F) {
	for _, seed := range []string{
		"",
		"plain text",
		"a < b & c",
		"<p>One</p><p>Two</p>",
		"a<br><br>b",
		`See <a href="https://example.com/x">the report</a> now`,
		`<a href="#top"><img alt="logo"></a>`,
		"<ul><li>A<ol start=\"5\"><li>B</ol><li>C</ul>",
		`<ol start="9223372036854775807"><li>a<li>b</ol>`,
		"<blockquote>a<blockquote>b</blockquote></blockquote>",
		"<pre>\na\n  b\n</pre>",
		"<table><tr><td></td><td>2</td></tr></table>",
		"a<script>alert(1)</script><style>p{}</style><!-- c -->b",
		"<title>t</title><template><p>x</p></template>",
		"<noscript><p>x</p></noscript><iframe><b>y</b></iframe><template></style>z",
		"</a></li></ul></pre></blockquote></script>",
		strings.Repeat("<ul><li>x", 40),
		strings.Repeat("<blockquote>", 40) + "x<br>y",
		"<a href=\"\n\">\xff</a>",
		"<p title=\"a > b\">&amp;&#x41;&bogus;&",
		"<",
		"<!",
		"\x00",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		text := htmlToText(input)

		assert.False(t, strings.HasPrefix(text, "\n"), "the text starts with a line break")
		assert.False(t, strings.HasSuffix(text, "\n"), "the text ends with a line break")
		assert.LessOrEqual(t, len(text), 16*len(input)+16, "the text outgrows its input")

		if utf8.ValidString(input) {
			assert.True(t, utf8.ValidString(text), "valid UTF-8 became invalid")
		}

		// HTML without a tag skips the tokenizer. A comment after it forces
		// the tokenizer and adds no text.
		if !strings.Contains(input, "<") {
			assert.Equal(t, htmlToText(input+"<!---->"), text, "text without a tag converts differently")
		}

		collapsed := strings.Join(strings.FieldsFunc(input, func(char rune) bool {
			return char < utf8.RuneSelf && isSpace(byte(char))
		}), " ")
		escaped := html.EscapeString(input)
		assert.Equal(t, collapsed, htmlToText(escaped))
		assert.Equal(t, collapsed, htmlToText("<i>"+escaped+"</i>"))
	})
}

// FuzzTagName checks the tag name read from a tag's own text against the name
// the tokenizer returns, for every tag of any input.
//
// A name longer than the buffer gives nil. A name that holds a null character
// is not compared, because the tokenizer replaces that character.
//
// The seed corpus covers start, end, and self-closing tags, upper case, each
// character that ends a name, names at and past the buffer's length, and tags
// that the input cuts off.
func FuzzTagName(f *testing.F) {
	for _, seed := range []string{
		"<p>a</p>",
		"<DIV CLASS=x></DiV>",
		"<br/><hr />",
		"<a\nhref=x><b\tid=y><i\fid=z><u\rid=w>",
		"<" + strings.Repeat("a", maxTagName) + "></" + strings.Repeat("B", maxTagName+1) + ">",
		"<x-1.b:c>",
		"<h1",
		"</blockquote",
		"<a\x00b>",
		"<é>",
		"<script><p></script><title><b></title>",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		tokenizer := nethtml.NewTokenizer(strings.NewReader(input))

		var buffer [maxTagName]byte

		for {
			switch tokenizer.Next() {
			case nethtml.ErrorToken:
				return
			case nethtml.StartTagToken, nethtml.EndTagToken, nethtml.SelfClosingTagToken:
				raw := bytes.Clone(tokenizer.Raw())
				got := tagName(raw, &buffer)
				want, _ := tokenizer.TagName()

				switch {
				case bytes.IndexByte(raw, 0) >= 0:
				case len(want) > maxTagName:
					assert.Nil(t, got, "a name longer than the buffer was read")
				default:
					assert.Equal(t, string(want), string(got))
				}
			default:
			}
		}
	})
}
