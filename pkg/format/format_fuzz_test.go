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

// FuzzMarkdownToHTML checks the HTML that any input renders to as Markdown.
//
// Every tag is one that Markdown produces, so HTML written in the input never
// becomes HTML in the output. No link or image target uses a script scheme,
// once its entities are decoded and the tabs, line breaks, and leading spaces
// that a browser ignores are removed. The output never ends with a line break.
// Valid UTF-8 stays valid.
//
// The seed corpus covers each construct, HTML written as blocks and inline,
// script links in mixed case and written with entities, and broken markup.
func FuzzMarkdownToHTML(f *testing.F) {
	for _, seed := range []string{
		"# Title\n\n**bold** _em_ `code` [link](https://example.com) ![img](https://example.com/a.png)",
		"- a\n- b\n\n1. c\n2. d\n\n> quote\n\n---\n\n```go\nx := 1\n```",
		"<div onclick=\"x()\">\nblock\n</div>\n\n<b>bold</b> <img src=x onerror=y> <!-- c -->",
		"[a](javascript:alert(1)) [b](JaVaScRiPt:x) [c](&#106;avascript:x) [d](<java\tscript:x>)",
		"[e](vbscript:x) [f](file:///etc/passwd) ![g](data:image/png;base64,AA) [h](data:text/html,x)",
		"[ref][r]\n\n[r]: javascript:x\n\n<https://example.com> <mailto:a@example.com>",
		"<javascript:alert(1)> <VBSCRIPT:x> <data:text/html,x> ![i](&#106;avascript:x)",
		"*a **b* c** [unclosed](x \\\n",
	} {
		f.Add(seed)
	}

	// tags lists the elements that Markdown renders to.
	tags := []string{
		"a", "blockquote", "br", "code", "em", "h1", "h2", "h3", "h4", "h5", "h6",
		"hr", "img", "li", "ol", "p", "pre", "strong", "ul",
	}

	f.Fuzz(func(t *testing.T, input string) {
		got, err := ConvertFormat(input, "markdown", "html")
		require.NoError(t, err)
		require.False(t, strings.HasSuffix(got, "\n"), "output ends with a line break")

		if utf8.ValidString(input) {
			require.True(t, utf8.ValidString(got), "valid UTF-8 became invalid")
		}

		tokenizer := nethtml.NewTokenizer(strings.NewReader(got))

		for {
			kind := tokenizer.Next()
			if kind == nethtml.ErrorToken {
				break
			}

			if kind != nethtml.StartTagToken && kind != nethtml.SelfClosingTagToken {
				continue
			}

			token := tokenizer.Token()
			require.Contains(t, tags, token.Data, "tag in %q", got)

			for _, attr := range token.Attr {
				if attr.Key == "href" || attr.Key == "src" {
					require.False(t, isScriptURL(attr.Val), "%s=%q in %q", attr.Key, attr.Val, got)
				}
			}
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

		collapsed := collapseSpace(input)
		escaped := html.EscapeString(input)
		assert.Equal(t, collapsed, htmlToText(escaped))
		assert.Equal(t, collapsed, htmlToText("<i>"+escaped+"</i>"))
	})
}

// FuzzHTMLToMarkdown checks the Markdown that any input converts to as HTML.
//
// The Markdown never starts or ends with a line break. Its length stays in
// proportion to the input, however deep the input nests lists, quotes, or
// marks. Valid UTF-8 stays valid. Text without a tag converts as it does
// through the tokenizer. Text that is escaped as HTML, alone or inside one
// element of each kind, renders from the Markdown to HTML with the same text
// as the input has. That checks that no character of the text is read as
// syntax or lost, and that each element keeps what it shows.
//
// The seed corpus covers each element the converter gives a rule to,
// characters that Markdown reads as syntax, tags without their end tags, deep
// nesting, and broken markup.
func FuzzHTMLToMarkdown(f *testing.F) {
	for _, seed := range []string{
		"",
		"plain text",
		"2 * 3 * 4 my_container_name a\\b [x] `y` <z> &amp;copy;",
		"# a\n1. b\n- c\n> d\n===\n~~~ e!",
		"<p>One</p><p>Two</p><br><br>",
		"<b>a</b><b>b</b><i>c<b>d</i>e</b>",
		"<code>a``b</code><pre>```\nx</pre>",
		`<a href="https://example.com/a b(c)&amp;copy">x</a><a href="javascript:x">y</a><a href="#top"></a>`,
		`<img src="x.png" alt="a]b"><img src="data:x" alt="c">`,
		"<ul><li>A<ol start=\"5\"><li>B</ol><li>C</ul>",
		`<ol start="9223372036854775807"><li>a<li>b</ol>`,
		"<blockquote><p>a</p><blockquote><p>b</p></blockquote></blockquote>",
		"<ul><li><blockquote><pre>a\n\nb</pre></blockquote></li></ul>",
		"<h2>a #</h2><table><tr><td></td><td><h1>2</h1></td></tr></table>",
		"</a></b></code></li></ul></pre></blockquote></h1>",
		strings.Repeat("<ul><li>x", 40),
		strings.Repeat("<blockquote>", 40) + "x<br>y",
		strings.Repeat("<ol start=\"999999999\"><li>", 10) + strings.Repeat("<br>x", 40),
		"<a href=\"" + strings.Repeat("x", 100) + "\">" + strings.Repeat("a<br>", 40),
		"<p title=\"a > b\">&amp;&#x41;&bogus;&",
		"<",
		"\x00",
	} {
		f.Add(seed)
	}

	// wrappers lists the elements that escaped text is checked inside.
	wrappers := []string{
		"%s", "<p>%s</p>", "<b>%s</b>", "<i>%s</i>", "<code>%s</code>", "<pre>%s</pre>", "<h2>%s</h2>",
		"<ul><li>%s</li></ul>", "<ol><li>%s</li></ol>", "<blockquote>%s</blockquote>",
		`<a href="https://example.com/">%s</a>`,
	}

	f.Fuzz(func(t *testing.T, input string) {
		markdown := htmlToMarkdown(input)

		assert.False(t, strings.HasPrefix(markdown, "\n"), "the Markdown starts with a line break")
		assert.False(t, strings.HasSuffix(markdown, "\n"), "the Markdown ends with a line break")
		assert.LessOrEqual(t, len(markdown), 64*len(input)+64, "the Markdown outgrows its input")

		if !strings.Contains(input, "<") {
			assert.Equal(t, htmlToMarkdown(input+"<!---->"), markdown, "text without a tag converts differently")
		}

		// CommonMark replaces a null character, so text with one cannot read
		// back as written.
		if !utf8.ValidString(input) || strings.ContainsRune(input, 0) {
			return
		}

		assert.True(t, utf8.ValidString(markdown), "valid UTF-8 became invalid")

		escaped := html.EscapeString(input)

		for _, wrapper := range wrappers {
			body := strings.Replace(wrapper, "%s", escaped, 1)
			assert.Equal(t, htmlToText(body), htmlToText(markdownToHTML(htmlToMarkdown(body))), "inside %s", wrapper)
		}
	})
}

// FuzzMarkdownToText checks that text on one line, with each ASCII punctuation
// character escaped by a backslash as CommonMark allows for every one of them,
// converts from Markdown back to itself with its whitespace collapsed. That
// checks that no character of plain text is read as a mark or lost. The text
// of any HTML is checked by [FuzzHTMLToText], and the HTML any Markdown renders
// to by [FuzzMarkdownToHTML].
//
// The seed corpus covers characters that look like marks, at the start of a
// line and inside words, HTML and entities written as text, and indentation.
func FuzzMarkdownToText(f *testing.F) {
	for _, seed := range []string{
		"# Title **bold** _em_ `code` [link](https://example.com) ![img](x.png)",
		"- a 1. b > quote --- ```go",
		"my_container_name 2*3*4 a\\*b",
		"Tag <latest> a &amp; b &#35;",
		"    indented",
	} {
		f.Add(seed)
	}

	// asciiPunctuation lists the characters CommonMark lets a backslash escape.
	const asciiPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

	f.Fuzz(func(t *testing.T, input string) {
		// CommonMark replaces a null character. Text with one cannot read back
		// as written.
		if !utf8.ValidString(input) || strings.ContainsRune(input, 0) {
			return
		}

		collapsed := collapseSpace(input)

		var escaped strings.Builder

		escaped.Grow(2 * len(collapsed))

		for _, char := range collapsed {
			if strings.ContainsRune(asciiPunctuation, char) {
				escaped.WriteByte('\\')
			}

			escaped.WriteRune(char)
		}

		text, err := ConvertFormat(escaped.String(), "markdown", "text")
		require.NoError(t, err)
		assert.Equal(t, collapsed, text)
	})
}

// FuzzTextToMarkdown checks that Markdown made from plain text reads as
// nothing but text.
//
// Its HTML may hold paragraphs and line breaks only. Any other tag means that
// text was read as syntax. Its words and lines are those of the text. The
// comparison collapses each line's whitespace and each run of blank lines.
//
// The seed corpus covers the characters that open each kind of block, inline
// marks, entities, indentation, and the three line endings.
func FuzzTextToMarkdown(f *testing.F) {
	for _, seed := range []string{
		"# Title **bold** _em_ `code` [link](https://example.com) ![img](x.png)",
		"- a\n+ b\n* c\n1. d\n2) e\n> f",
		"a\n===\nb\n---\n\n***\n~~~\nc\n```\nd",
		"Tag <latest> <https://example.com> a &amp; b &#35; &copy",
		"    a\n\n\tb\n  # c\n\n   \t d",
		"[a]: https://example.com\n[a]",
		"a\\\nb  \nc\r\n    d\r# e",
		"a\n\n\f\n    # b",
		"    \ra",
	} {
		f.Add(seed)
	}

	tags := strings.NewReplacer("<p>", "", "</p>", "", "<br>", "")

	f.Fuzz(func(t *testing.T, input string) {
		markdown := textToMarkdown(input)

		assert.Equal(t, strings.Count(input, "\n"), strings.Count(markdown, "\n"), "the line breaks changed")

		// CommonMark replaces a null character. Text with one cannot read back
		// as written.
		if !utf8.ValidString(input) || strings.ContainsRune(input, 0) {
			return
		}

		rendered := markdownToHTML(markdown)
		assert.NotContains(t, tags.Replace(rendered), "<", "text was read as syntax")

		// A form feed or a lone carriage return displays as a space. The
		// Markdown parser still counts a line of nothing else as text, which
		// the comparison below does not.
		input = strings.ReplaceAll(input, "\r\n", "\n")
		if strings.ContainsAny(input, "\r\f") {
			return
		}

		var lines []string

		for line := range strings.SplitSeq(input, "\n") {
			line = collapseSpace(line)
			if line != "" || len(lines) > 0 && lines[len(lines)-1] != "" {
				lines = append(lines, line)
			}
		}

		assert.Equal(t, strings.TrimSuffix(strings.Join(lines, "\n"), "\n"), htmlToText(rendered))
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

// collapseSpace joins the words of a text with single spaces, as HTML shows
// text, splitting at ASCII whitespace only.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the words, each pair separated by one space.
func collapseSpace(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(char rune) bool {
		return char < utf8.RuneSelf && isSpace(byte(char))
	}), " ")
}

// isScriptURL reports whether a browser would read a URL with a scheme that
// can run script or reach local files.
//
// The URL Standard removes tabs and line breaks from a URL and trims leading
// spaces and control characters before reading its scheme. A data URL is
// allowed only for PNG, GIF, JPEG, and WebP images.
//
// Parameters:
//   - target: the decoded value of an href or src attribute.
//
// Returns:
//   - bool: whether the target uses such a scheme.
func isScriptURL(target string) bool {
	target = strings.TrimLeftFunc(target, func(r rune) bool { return r <= ' ' })
	target = strings.ToLower(strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(target))
	hasPrefix := func(prefix string) bool { return strings.HasPrefix(target, prefix) }

	if slices.ContainsFunc([]string{"data:image/png", "data:image/gif", "data:image/jpeg", "data:image/webp"}, hasPrefix) {
		return false
	}

	return slices.ContainsFunc([]string{"javascript:", "vbscript:", "file:", "data:"}, hasPrefix)
}
