package format

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvertFormatHTMLToText verifies the plain text that HTML converts to.
//
// Each group of rows covers one rule. Inline tags vanish. Whitespace
// collapses. Block elements start their own lines. Lists, links, images, and
// tables keep what a reader needs from them.
func TestConvertFormatHTMLToText(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"empty string", "", ""},
		{"plain text", "plain text", "plain text"},
		{"bold", "<b>bold</b>", "bold"},
		{"inline tags keep the space between words", "<b>a</b> <i>b</i>", "a b"},
		{"inline tags add no space", "a  b<i>c</i>", "a bc"},
		{"unknown tag", "<blink>a</blink>b", "ab"},
		{"upper-case tags", "<P>a</P><P>b</P>", "a\n\nb"},
		{"unicode content", "<p>你好</p>", "你好"},

		{"escaped entities", "&lt;escaped&gt; &amp; more", "<escaped> & more"},
		{"entity in an attribute", `<a href="https://example.com/?a=1&amp;b=2">go</a>`, "go (https://example.com/?a=1&b=2)"},
		{"unclosed tag text", "a < b", "a < b"},
		{"attribute holding a closing bracket", `<span title="a > b">t</span>`, "t"},

		{"whitespace collapses", "a  \n\t b", "a b"},
		{"whitespace around the text is dropped", "  \n a \n ", "a"},
		{"whitespace between blocks is dropped", "<p>a</p> \n <p>b</p>", "a\n\nb"},
		{"whitespace at a line start is dropped", "a<br>  b", "a\nb"},
		{"whitespace before a line break is dropped", "a  <br>b", "a\nb"},
		{"non-breaking space is kept", "a&nbsp;&nbsp;b", "a\u00a0\u00a0b"},

		{"paragraph", "<p>hello</p>", "hello"},
		{"multiple paragraphs", "<p>A</p><p>B</p>", "A\n\nB"},
		{"paragraphs without end tags", "<p>A<p>B", "A\n\nB"},
		{"text before a paragraph", "intro<p>A</p>outro", "intro\n\nA\n\noutro"},
		{"heading", "<h1>Title</h1>", "Title"},
		{"heading before a paragraph", "<h2>Title</h2><p>Body</p>", "Title\n\nBody"},
		{"every heading level", "<h1>1</h1><h2>2</h2><h3>3</h3><h4>4</h4><h5>5</h5><h6>6</h6>", "1\n\n2\n\n3\n\n4\n\n5\n\n6"},
		{"nested blocks leave one blank line", "<div><p>nested</p></div><div><p>again</p></div>", "nested\n\nagain"},
		{"divs take a line each", "<div>a</div><div>b</div>", "a\nb"},
		{"horizontal rule separates blocks", "a<hr>b", "a\n\nb"},
		{"horizontal rule alone", "<hr>", ""},

		{"line break", "a<br>b", "a\nb"},
		{"self-closing line break", "a<br/>b", "a\nb"},
		{"two line breaks leave a blank line", "a<br><br>b", "a\n\nb"},
		{"line break alone", "<br>", ""},
		{"line breaks around the text are dropped", "<br><br>a<br><br>", "a"},
		{"line break inside a paragraph", "<p>a<br>b</p><p>c</p>", "a\nb\n\nc"},

		{"unordered list", "<ul><li>A</li><li>B</li></ul>", "- A\n- B"},
		{"ordered list", "<ol><li>A</li><li>B</li></ol>", "1. A\n2. B"},
		{"ordered list with a start", `<ol start="5"><li>A</li><li>B</li></ol>`, "5. A\n6. B"},
		{"ordered list with a start that is no number", `<ol start="x"><li>A</li></ol>`, "1. A"},
		{
			"ordered list at the largest number",
			`<ol start="` + strconv.Itoa(math.MaxInt) + `"><li>A<li>B</ol>`,
			strconv.Itoa(math.MaxInt) + ". A\n" + strconv.Itoa(math.MaxInt) + ". B",
		},
		{"list items without end tags", "<ul><li>A<li>B</ul>", "- A\n- B"},
		{"list between paragraphs", "<p>a</p><ul><li>b</li></ul><p>c</p>", "a\n\n- b\n\nc"},
		{"list between words", "a<ul><li>b</li></ul>c", "a\n\n- b\n\nc"},
		{"nested list", "<ul><li>A<ul><li>B</li><li>C</li></ul></li><li>D</li></ul>", "- A\n  - B\n  - C\n- D"},
		{"ordered list inside an unordered list", "<ul><li>A<ol><li>B</li></ol></li></ul>", "- A\n  1. B"},
		{"list item outside a list", "<li>A</li>", "- A"},
		{"list item with two lines", "<ul><li>A<br>B</li><li>C</li></ul>", "- A\nB\n- C"},
		{"empty list item", "<ul><li></li><li>B</li></ul>", "- B"},
		{"empty list item before a paragraph", "<ul><li></li></ul><p>a</p>", "a"},
		{"empty list item outside a list", "<li></li><p>a</p>", "a"},
		{"empty list item without an end tag", "<ul><li></ul><p>a</p>", "a"},
		{"empty list inside a list item", "<ol><li><ul></ul>A</li><li>B</li></ol>", "1. A\n2. B"},
		{"list item holding a paragraph", "<ul><li><p>A</p></li><li><p>B</p></li></ul>", "- A\n\n- B"},
		{"definition list", "<dl><dt>T</dt><dd>D</dd></dl>", "T\nD"},
		{"definition list between words", "a<dl><dt>T</dt><dd>D</dd></dl>b", "a\n\nT\nD\n\nb"},

		{"link", `<a href="http://example.com">link</a>`, "link (http://example.com)"},
		{"link inside a sentence", `See <a href="https://example.com/x">the report</a> now`, "See the report (https://example.com/x) now"},
		{"link whose text is its target", `<a href="https://example.com">https://example.com</a>`, "https://example.com"},
		{"link without a target", "<a>text</a>", "text"},
		{"link to a place in the page", `<a href="#top">up</a>`, "up"},
		{"link without text", `<a href="https://example.com"></a>`, "https://example.com"},
		{"link holding an image", `<a href="https://example.com"><img src="x.png" alt="logo"></a>`, "logo (https://example.com)"},
		{"link with formatted text", `<a href="https://example.com"><b>bold</b> text</a>`, "bold text (https://example.com)"},
		{"link with padded text", `<a href=" https://example.com "> go </a>.`, "go (https://example.com) ."},
		{"link without an end tag", `<a href="https://example.com">go`, "go (https://example.com)"},
		{"link opened inside a link", `<a href="https://a.example">a<a href="https://b.example">b</a>`, "a (https://a.example)b (https://b.example)"},
		{"link without text after a link", `<a href="https://a.example">a</a><a href="https://b.example"></a>`, "a (https://a.example)https://b.example"},
		{"link whose text is its target, after a word", `see <a href="https://example.com">https://example.com</a>`, "see https://example.com"},
		{"link whose target adds a slash to its text", `<a href="https://example.com/">https://example.com</a>`, "https://example.com"},
		{"link whose text adds a slash to its target", `<a href="https://example.com">https://example.com/</a>`, "https://example.com/"},
		{"mail link whose text is its address", `<a href="mailto:ops@example.com">ops@example.com</a>`, "ops@example.com"},
		{"mail link whose text is its target", `<a href="mailto:ops@example.com">mailto:ops@example.com</a>`, "mailto:ops@example.com"},
		{"mail link with other text", `<a href="mailto:ops@example.com">write to us</a>`, "write to us (mailto:ops@example.com)"},
		{"link whose target escapes its text", `<a href="https://example.com/caf%C3%A9%7Cb">https://example.com/café|b</a>`, "https://example.com/café|b"},
		{"link whose target has an invalid escape", `<a href="https://example.com/%zz">https://example.com/%zz</a>`, "https://example.com/%zz"},
		{"link whose escaped target is another path", `<a href="https://example.com/%61">https://example.com/b</a>`, "https://example.com/b (https://example.com/%61)"},
		{"link whose target escapes a delimiter its text holds", `<a href="https://example.com/a%3Fb">https://example.com/a?b</a>`, "https://example.com/a?b (https://example.com/a%3Fb)"},
		{"link whose target escapes a percent sign", `<a href="https://example.com/%2541">https://example.com/%41</a>`, "https://example.com/%41 (https://example.com/%2541)"},
		{"link whose text keeps an escaped delimiter", `<a href="https://example.com/a%3Fb/">https://example.com/a%3Fb</a>`, "https://example.com/a%3Fb"},
		{"link whose text keeps the escapes of its target", `<a href="https://example.com/caf%C3%A9/">https://example.com/caf%C3%A9</a>`, "https://example.com/caf%C3%A9"},
		{"mail link whose text keeps the escapes of its address", `<a href="mailto:caf%C3%A9@example.com">caf%C3%A9@example.com</a>`, "caf%C3%A9@example.com"},
		{"link whose target escapes a backslash its text holds", `<a href="https://example.com/a%5Cb">https://example.com/a\b</a>`, `https://example.com/a\b (https://example.com/a%5Cb)`},
		{
			"preformatted link whose target escapes a tab its text holds",
			"<pre><a href=\"https://example.com/a%09b\">https://example.com/a\tb</a></pre>",
			"https://example.com/a\tb (https://example.com/a%09b)",
		},
		{
			"preformatted link whose target escapes a line break its text holds",
			"<pre><a href=\"https://example.com/a%0Ab\">https://example.com/a\nb</a></pre>",
			"https://example.com/a\nb (https://example.com/a%0Ab)",
		},
		{"preformatted link whose text keeps an escaped tab", "<pre><a href=\"https://example.com/a%09b\">https://example.com/a%09b</a></pre>", "https://example.com/a%09b"},
		{"mail link whose text is its escaped target", `<a href="mailto:caf%C3%A9@example.com">mailto:café@example.com</a>`, "mailto:café@example.com"},
		{
			"preformatted link whose target escapes a space its text ends with",
			`<pre><a href="https://example.com/a%20">https://example.com/a </a></pre>`,
			"https://example.com/a  (https://example.com/a%20)",
		},
		{
			"preformatted link whose target escapes a space its text starts with",
			`<pre><a href="%20https://example.com/a"> https://example.com/a</a></pre>`,
			" https://example.com/a (%20https://example.com/a)",
		},
		{"link whose target escapes a space inside its text", `<a href="https://example.com/a%20b">https://example.com/a b</a>`, "https://example.com/a b"},
		{"link whose text is another path", `<a href="https://example.com/a/">https://example.com/b</a>`, "https://example.com/b (https://example.com/a/)"},
		{"link target with a tab and line breaks", "<blockquote><a href=\"https://example.com/a\r\n\tb\">go</a></blockquote>", "> go (https://example.com/ab)"},

		{"image alt text", `<img src="test.png" alt="alt text"/>`, "alt text"},
		{"image without alt text", `a<img src="test.png">b`, "ab"},

		{"comment", "a<!-- comment -->b", "ab"},
		{"doctype", "<!DOCTYPE html><p>a</p>", "a"},
		{"script", "a<script>alert('xss')</script>b", "ab"},
		{"style", "a<style>p { color: red }</style>b", "ab"},
		{"title", "<html><head><title>T</title></head><body><p>a</p></body></html>", "a"},
		{"template", "a<template><p>hidden</p></template>b", "ab"},
		{"tags inside a skipped element", "<template><ul><li>x</li></ul><pre>y</pre></template>a", "a"},
		{"stray end tag before a skipped element", "</script>a<script>x</script>b", "ab"},
		{"stray end tag inside a template", "a<template>x</style>hidden</template>b", "ab"},
		{"stray template end tag before a template", "</template>a<template>x</template>b", "ab"},
		{"script inside a template", "a<template><script>x</script>hidden</template>b", "ab"},
		{"iframe", `a<iframe src="https://example.com"><b>fallback</b></iframe>b`, "ab"},
		{"noembed and noframes", "a<noembed><b>x</b></noembed>b<noframes><i>y</i></noframes>c", "abc"},
		{"noscript content is read as HTML", "a<noscript><p>Enable <b>scripts</b></p></noscript>", "a\n\nEnable scripts"},
		{"noscript inside a template", "a<template><noscript><p>x</p></noscript></template>b", "ab"},
		{"template end tag inside noscript", "a<template><noscript>x</template>b</noscript>c", "abc"},

		{"blockquote", "<p>a</p><blockquote>quoted</blockquote><p>b</p>", "a\n\n> quoted\n\nb"},
		{"blockquote with two lines", "<blockquote>a<br>b</blockquote>", "> a\n> b"},
		{"nested blockquote", "<blockquote>a<blockquote>b</blockquote></blockquote>", "> a\n\n> > b"},
		{"list inside a blockquote", "<blockquote><ul><li>a</li></ul></blockquote>", "> - a"},
		{"stray blockquote end tag before a blockquote", "</blockquote><blockquote>a</blockquote>", "> a"},

		{"preformatted text keeps its layout", "<pre>a\n  b\n\nc</pre>", "a\n  b\n\nc"},
		{"preformatted text drops its first line break", "<pre>\na\n</pre>", "a"},
		{"preformatted code", "<p>run</p><pre><code>go test\n</code></pre><p>done</p>", "run\n\ngo test\n\ndone"},
		{"preformatted text keeps its spaces", "<pre>a   b</pre>", "a   b"},
		{"text after preformatted text collapses", "<pre>a</pre>b   c", "a\n\nb c"},
		{"preformatted text after a comment keeps its line break", "<pre>a<!-- c -->\nb</pre>", "a\nb"},
		{"preformatted text keeps a line break after a leading comment", "x<pre><!-- c -->\na</pre>", "x\n\n\na"},
		{"preformatted text keeps a line break after a leading tag", "x<pre><code>\na</code></pre>", "x\n\n\na"},
		{"stray preformatted end tag before preformatted text", "</pre><pre>a  b</pre>", "a  b"},
		{"preformatted text after a word drops its first line break", "x<pre>\na</pre>", "x\n\na"},
		{"nested preformatted text drops its first line break", "x<pre><pre>\na</pre></pre>", "x\n\na"},
		{"preformatted text keeps a line break after a stray end tag", "x<pre></b>\na</pre>", "x\n\n\na"},

		{"table", "<table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>", "A\tB\n1\t2"},
		{"table with an empty cell", "<table><tr><td></td><td>2</td></tr></table>", "\t2"},
		{"table cell with padded text", "<table><tr><td> 1 </td><td> 2 </td></tr></table>", "1\t2"},
		{"table cell with formatted text", "<table><tr><td>1</td><td>2<b>x</b> y</td></tr></table>", "1\t2x y"},
		{"table row with empty last cells", "<table><tr><td>1</td><td></td><td></td></tr><tr><td>3</td></tr></table>", "1\n3"},
		{"table row with empty middle cells", "<table><tr><td>1</td><td></td><td></td><td>4</td></tr></table>", "1\t\t\t4"},
		{"table at the end with an empty last cell", "<table><tr><td>1</td><td></td></tr></table>", "1"},
		{"table cells holding paragraphs", "<table><tr><td><p>1</p></td><td><p>2</p></td></tr><tr><td><p>3</p></td><td><p>4</p></td></tr></table>", "1\t2\n3\t4"},
		{"table cell holding a paragraph before a plain cell", "<table><tr><td><p>1</p></td><td>2</td></tr></table>", "1\t2"},
		{"table cell holding a div after a plain cell", "<table><tr><td>1</td><td><div>2</div></td></tr></table>", "1\t2"},
		{"table cell holding two paragraphs", "<table><tr><td><p>a</p><p>b</p></td><td>c</td></tr></table>", "a\n\nb\tc"},
		{"table cell holding a list", "<table><tr><td>x</td><td><ul><li>a</li><li>b</li></ul></td></tr></table>", "x\t- a\n- b"},
		{"table cell ending with a line break", "<table><tr><td>1<br></td><td>2</td></tr></table>", "1\t2"},
		{"empty table cell before a paragraph cell", "a<table><tr><td></td><td><p>2</p></td></tr></table>", "a\n\n\t2"},
		{"table of paragraph cells before a paragraph", "<table><tr><td><p>1</p></td></tr></table><p>b</p>", "1\n\nb"},
		{"table rows without end tags", "<table><tr><td>1<td>2<tr><td>3</table>after", "1\t2\n3\n\nafter"},
		{"table row without text before a paragraph", "a<table><tr><td></td></tr></table><p>b</p>", "a\n\nb"},
		{"table inside a table cell", "<table><tr><td>a</td><td><table><tr><td>x</td></tr></table></td></tr></table>", "a\nx"},
		{"table row starting with an empty cell after a row", "<table><tr><td>1</td></tr><tr><td></td><td>2</td></tr></table>", "1\n\t2"},
		{"table ending with an empty row before a paragraph", "<table><tr><td>a</td></tr><tr><td></td></tr></table><p>b</p>", "a\n\nb"},
		{"table ending inside an empty cell", "<table><tr><td>1<td></table>after", "1\n\nafter"},
		{"text after a table row", "<table><tr><td>1</td><td></td></tr>x", "1\nx"},
		{"blockquote in a later table cell", "<table><tr><td>x</td><td><blockquote>q</blockquote></td></tr></table>", "x\t> q"},
		{"blockquote in the first table cell", "<table><tr><td><blockquote>q</blockquote></td><td>x</td></tr></table>", "> q\tx"},
		{"blockquote in a table cell after an empty cell", "a<table><tr><td></td><td><blockquote>q</blockquote></td></tr></table>", "a\n\n\t> q"},
		{"table inside a blockquote", "<blockquote><table><tr><td>a</td><td>b</td></tr><tr><td>c</td></tr></table></blockquote>", "> a\tb\n> c"},
		{"blockquote in a cell of a table inside a blockquote", "<blockquote><table><tr><td>a</td><td><blockquote>q</blockquote></td></tr></table></blockquote>", "> a\t> q"},
		{"table with an empty first cell inside a blockquote", "<blockquote><table><tr><td></td><td>b</td></tr></table></blockquote>", "> \tb"},
		{"blockquote ending inside an empty table cell", "<blockquote><table><tr><td></blockquote>x", "x"},
		{"blockquote with two lines in a later table cell", "<table><tr><td>x</td><td><blockquote>q<br>r</blockquote></td></tr></table>", "x\t> q\n> r"},
		{"line break opening a later table cell", "<table><tr><td>a</td><td><br>b</td></tr></table>", "a\n\tb"},
		{"line break after a block opening a later table cell", "<table><tr><td>a</td><td><p><br>b</p></td></tr></table>", "a\n\tb"},
		{"preformatted text opening a later table cell", "<table><tr><td>a</td><td><pre>\n\nx\ny</pre></td></tr></table>", "a\n\tx\ny"},
		{"table between paragraphs", "<p>a</p><table><tr><td>1</td></tr></table><p>b</p>", "a\n\n1\n\nb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "html", "text")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestHTMLToTextDeepNesting verifies that lists and quotes nested past eight
// levels indent no further, which keeps the text in proportion to the HTML.
func TestHTMLToTextDeepNesting(t *testing.T) {
	t.Parallel()

	const depth = 50

	lists := htmlToText(strings.Repeat("<ul><li>x", depth))
	assert.True(t, strings.HasSuffix(lists, "\n"+strings.Repeat("  ", 7)+"- x"), "the deepest item is indented by seven levels")

	quotes := htmlToText(strings.Repeat("<blockquote>", depth) + "x")
	assert.Equal(t, strings.Repeat("> ", 8)+"x", quotes)
}

// TestTagName verifies the tag name read from a tag's own text.
//
// The name ends at whitespace, a slash, a closing bracket, or the end of the
// text. It is lower-cased.
func TestTagName(t *testing.T) {
	t.Parallel()

	// tests lists the tags and the name each should give.
	tests := []struct {
		name     string
		raw      string
		expected []byte
	}{
		{"start tag", "<p>", []byte("p")},
		{"end tag", "</p>", []byte("p")},
		{"upper case", "<DIV>", []byte("div")},
		{"mixed case end tag", "</BlockQuote>", []byte("blockquote")},
		{"attribute after a space", `<a href="x">`, []byte("a")},
		{"attribute after a line break", "<a\nhref=x>", []byte("a")},
		{"attribute after a tab", "<a\thref=x>", []byte("a")},
		{"attribute after a form feed", "<a\fhref=x>", []byte("a")},
		{"attribute after a carriage return", "<a\rhref=x>", []byte("a")},
		{"self-closing", "<br/>", []byte("br")},
		{"cut off", "<h1", []byte("h1")},
		{"digits and punctuation", "<x-1.b:c>", []byte("x-1.b:c")},
		{"characters next to the letters", "<x@[`{>", []byte("x@[`{")},
		{"longest name that fits", "<" + strings.Repeat("a", maxTagName) + ">", []byte(strings.Repeat("a", maxTagName))},
		{"longest name that fits, cut off", "<" + strings.Repeat("a", maxTagName), []byte(strings.Repeat("a", maxTagName))},
		{"name longer than the buffer", "<" + strings.Repeat("a", maxTagName+1) + ">", nil},
		{"name longer than the buffer, cut off", "</" + strings.Repeat("A", maxTagName+1), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buffer [maxTagName]byte

			assert.Equal(t, tt.expected, tagName([]byte(tt.raw), &buffer))
		})
	}
}
