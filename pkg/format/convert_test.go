package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvertFormatSameFormat verifies that converting a body to its own
// format returns it unchanged.
func TestConvertFormatSameFormat(t *testing.T) {
	t.Parallel()

	body := "hello world"

	got, err := ConvertFormat(body, "text", "text")
	require.NoError(t, err)
	assert.Equal(t, body, got)
}

// TestConvertFormatMarkdownToText verifies that Markdown converts to the text
// of the HTML it renders to. Formatting marks go. Characters that only look
// like marks stay, as do link targets, list markers, and line breaks.
func TestConvertFormatMarkdownToText(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"heading", "# Heading", "Heading"},
		{"bold", "**bold**", "bold"},
		{"italic", "*italic*", "italic"},
		{"underscore italic", "_italic_", "italic"},
		{"code", "`code`", "code"},
		{"link", "[link](http://example.com)", "link (http://example.com)"},
		{"autolink", "<https://example.com>", "https://example.com"},
		{"autolink with escaped characters", "<https://example.com/café|b>", "https://example.com/café|b"},
		{"link to an escaped delimiter", "[https://example.com/a?b](https://example.com/a%3Fb)", "https://example.com/a?b (https://example.com/a%3Fb)"},
		{"script link", "[x](javascript:alert(1))", "x"},
		{"image alt text", "![alt text](http://example.com/image.png)", "alt text"},
		{"plain text", "plain text", "plain text"},
		{"underscores inside a word", "my_container_name updated", "my_container_name updated"},
		{"underscores in code", "`a_b_c`", "a_b_c"},
		{"asterisks inside a word", "2*3*4 = 24", "234 = 24"},
		{"list item", "- list item", "- list item"},
		{"ordered list", "1. first\n2. second", "1. first\n2. second"},
		{"nested list", "- a\n  - b", "- a\n  - b"},
		{"line break", "line one\nline two", "line one\nline two"},
		{"block quote", "> quoted", "> quoted"},
		{"code block", "```\ncode  block\n```", "code  block"},
		{"escaped asterisk", "\\*x\\*", "*x*"},
		{"escaped underscore", "\\_x\\_", "_x_"},
		{"unclosed italic", "*x", "*x"},
		{"hr", "---", ""},
		{"multiple headings", "# H1\n## H2\n### H3", "H1\n\nH2\n\nH3"},
		{"mixed formatting", "# Title\n\nHello **bold** and *italic* world!", "Title\n\nHello bold and italic world!"},
		{"HTML shown as text", "a<b>c&d\"e", "a<b>c&d\"e"},
		{"entity reference", "a &amp; b", "a & b"},
		{"surrounding spaces", "  padded  ", "padded"},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "markdown", "text")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestConvertFormatTextToMarkdown verifies that markdown special characters in
// plain text are escaped.
func TestConvertFormatTextToMarkdown(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"plain text", "plain text", "plain text"},
		{"asterisk", "use * for emphasis", "use \\* for emphasis"},
		{"underscore", "use _ for emphasis", "use \\_ for emphasis"},
		{"backtick", "code: `cmd`", "code: \\`cmd\\`"},
		{"bracket", "[not a link]", "\\[not a link]"},
		{"multiple special", "*_`[", "\\*\\_\\`\\["},
		{"empty string", "", ""},
		{"unicode safe", "你好世界", "你好世界"},
		{"mixed safe and special", "hello * world", "hello \\* world"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "text", "markdown")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestConvertFormatTextToHTML verifies that HTML special characters in plain
// text are escaped as entities.
func TestConvertFormatTextToHTML(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"angle brackets", "<script>", "&lt;script&gt;"},
		{"ampersand", "a&b", "a&amp;b"},
		{"quotes", `a"b'c`, "a&#34;b&#39;c"},
		{"mixed entities", "<>&\"'", "&lt;&gt;&amp;&#34;&#39;"},
		{"plain text", "hello world", "hello world"},
		{"empty string", "", ""},
		{"unicode content", "你好世界", "你好世界"},
		{"newlines preserved", "line1\nline2", "line1\nline2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "text", "html")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestConvertFormatHTMLToMarkdown verifies that basic HTML tags convert to
// their markdown forms.
func TestConvertFormatHTMLToMarkdown(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"strong", "<strong>bold</strong>", "**bold**"},
		{"b tag", "<b>bold</b>", "**bold**"},
		{"em tag", "<em>italic</em>", "_italic_"},
		{"i tag", "<i>italic</i>", "_italic_"},
		{"h1 and h2", "<h1>A</h1><h2>B</h2>", "# A\n## B"},
		{"h3 through h6", "<h3>A</h3><h4>B</h4><h5>C</h5><h6>D</h6>", "### A\n#### B\n##### C\n###### D"},
		{"paragraphs", "<p>A</p><p>B</p>", "A\n\nB"},
		{"line break", "<br>", ""},
		{"self-closing br", "<br/>", ""},
		{"nested emphasis", "<p><strong>bold</strong> and <em>italic</em></p>", "**bold** and _italic_"},
		{"empty strong", "<strong></strong>", "****"},
		{"empty em", "<em></em>", "__"},
		{"unknown tags ignored", "<div>text</div>", "text"},
		{"self-closing img", "<img src=\"test.png\" alt=\"alt text\"/>", ""},
		{"unicode content", "<p>你好</p>", "你好"},
		{"empty string", "", ""},
		{"mixed headings and paragraphs", "<h1>Title</h1><p>Body</p>", "# Title\nBody"},
		{"multiple list items", "<ul><li>A</li><li>B</li></ul>", "AB"},
		{"horizontal rule", "<hr>", ""},
		{"comment", "<!-- comment -->", ""},
		{"heading with nested bold", "<h1><strong>Title</strong></h1>", "# **Title**"},
		{"paragraph with nested italic", "<p>text <em>italic</em> text</p>", "text _italic_ text"},
		{"anchor link", `<a href="http://example.com">link</a>`, "[link](http://example.com)"},
		{"anchor single quotes", `<a href='http://example.com'>link</a>`, "[link](http://example.com)"},
		{"html entities decoded", "&lt;script&gt;", "<script>"},
		{"anchor with nested bold", `<a href="http://example.com"><strong>bold</strong> link</a>`, "[**bold** link](http://example.com)"},
		{"anchor without href", "<a>link</a>", "[link]"},
		{"anchor preserves href case", `<a href="http://example.com/Path?Token=Abc">link</a>`, "[link](http://example.com/Path?Token=Abc)"},
		{"mixed entities and tags", "<p>a&amp;b</p>", "a&b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "html", "markdown")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestConvertFormatRoundTrip verifies the markdown that a conversion to HTML
// and back produces.
//
// Italic text comes back with underscores, and escaped delimiters come back as
// literal characters.
func TestConvertFormatRoundTrip(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"escaped asterisk", "\\*x\\*", "*x*"},
		{"simple italic star", "*x*", "_x_"},
		{"escaped underscore", "\\_x\\_", "_x_"},
		{"simple italic underscore", "_x_", "_x_"},
		{"bold roundtrip", "**bold**", "**bold**"},
		{"nested emphasis", "***bold and italic***", "_**bold and italic**_"},
		{"escaped in heading", "# \\*Title\\*", "# *Title*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			html, err := ConvertFormat(tt.input, "markdown", "html")
			require.NoError(t, err)

			back, err := ConvertFormat(html, "html", "markdown")
			require.NoError(t, err)

			assert.Equal(t, tt.want, back)
		})
	}
}

// TestConvertFormatUnsupported verifies that a conversion from or to an
// unknown format fails.
func TestConvertFormatUnsupported(t *testing.T) {
	t.Parallel()

	// tests lists format pairs that have no conversion.
	tests := []struct {
		name         string
		from         string
		targetFormat string
		expectError  bool
	}{
		{"xml to text", "xml", "text", true},
		{"unknown format", "unknown", "text", true},
		{"text to xml", "text", "xml", true},
		{"markdown to xml", "markdown", "xml", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := ConvertFormat("body", tt.from, tt.targetFormat)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestConvertFormatEmptyInputs verifies that every conversion of an empty body
// returns an empty body.
func TestConvertFormatEmptyInputs(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name         string
		input        string
		from         string
		targetFormat string
		expected     string
	}{
		{"empty markdown to text", "", "markdown", "text", ""},
		{"empty html to text", "", "html", "text", ""},
		{"empty text to markdown", "", "text", "markdown", ""},
		{"empty text to html", "", "text", "html", ""},
		{"empty markdown to html", "", "markdown", "html", ""},
		{"empty html to markdown", "", "html", "markdown", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, tt.from, tt.targetFormat)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestConvertFormatUnicodePreservation verifies that conversions keep
// non-ASCII text intact.
func TestConvertFormatUnicodePreservation(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name         string
		input        string
		from         string
		targetFormat string
		expected     string
	}{
		{"chinese markdown to text", "# 你好\n\n*测试*", "markdown", "text", "你好\n\n测试"},
		{"emoji markdown to html", "Hello 🌍", "markdown", "html", "<p>Hello 🌍</p>"},
		{"cyrillic html to text", "<p>Привет</p>", "html", "text", "Привет"},
		{"arabic text to html", "مرحبا", "text", "html", "مرحبا"},
		{"mixed unicode markdown to html", "# 你好 **world**", "markdown", "html", "<h1>你好 <strong>world</strong></h1>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, tt.from, tt.targetFormat)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}
