package format

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvertFormatHTMLToMarkdown verifies the Markdown that HTML converts to.
//
// Each group of rows covers one rule. Inline elements keep their marks, text
// is escaped so it reads as written, and blocks keep the structure that
// Markdown has for them.
func TestConvertFormatHTMLToMarkdown(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"empty string", "", ""},
		{"plain text", "plain text", "plain text"},
		{"unknown tag", "<blink>a</blink>b", "ab"},
		{"unicode content", "<p>你好</p>", "你好"},
		{"whitespace collapses", "a  \n\t b", "a b"},
		{"attribute holding a closing bracket", `<span title="a > b">t</span>`, "t"},
		{"comment", "a<!-- comment -->b", "ab"},
		{"script", "a<script>alert('xss')</script>b", "ab"},
		{"style", "a<style>p { color: red }</style>b", "ab"},
		{"template", "a<template><p>hidden</p></template>b", "ab"},

		{"strong", "<strong>bold</strong>", "**bold**"},
		{"b tag", "<b>bold</b>", "**bold**"},
		{"em tag", "<em>italic</em>", "*italic*"},
		{"i tag", "<i>italic</i>", "*italic*"},
		{"marks between words", "<p><strong>bold</strong> and <em>italic</em></p>", "**bold** and *italic*"},
		{"empty strong", "<strong></strong>", ""},
		{"empty em", "a<em> </em>b", "a b"},
		{"marks keep the space around their text outside", "a<b> x </b>y", "a **x** y"},
		{"emphasis inside a word", "a<i>b</i>c", "a*b*c"},
		{"strong and emphasis", "<b><i>x</i></b>", "***x***"},
		{"adjacent strong elements join", "<b>a</b><b>b</b>", "**ab**"},
		{"strong inside strong", "<b>a<b>b</b>c</b>", "**abc**"},
		{"strong across a line break", "<b>a<br>b</b>", "**a**\n**b**"},
		{"strong across paragraphs", "<b><p>a</p><p>b</p></b>", "**a**\n\n**b**"},
		{"marks closed out of order", "<b><i>x</b>y</i>", "***x***y"},
		{"strong without an end tag", "<b>x", "**x**"},
		{"strong holding whitespace alone", "<b>&nbsp;</b>", "\u00a0"},
		{"whitespace beyond ASCII outside strong text", "<b>&nbsp;a&nbsp;</b>b", "\u00a0**a**\u00a0b"},
		{"whitespace beyond ASCII after a space in strong text", "<b>a <span>&nbsp;</span></b>b", "**a** \u00a0b"},
		{"other inline elements keep their text", "<del>a</del> <u>b</u> <span>c</span>", "a b c"},

		{"code", "<code>a_b *c* [d]</code>", "`a_b *c* [d]`"},
		{"code holding a backtick", "<code>a`b</code>", "``a`b``"},
		{"code starting with a backtick", "<code>`x</code>", "`` `x ``"},
		{"code holding a run of backticks", "<code>``x</code>", "``` ``x ```"},
		{"code collapses whitespace", "<code> a \n b </code>c", "`a b` c"},
		{"code holding formatted text", "<code><b>x</b> <a href=\"https://example.com\">y</a></code>", "`x y`"},
		{"code holding an image", `<code>a<img src="https://example.com/a.png" alt="b"></code>`, "`ab`"},
		{"code across a line break", "<code>a<br>b</code>", "`a`\n`b`"},
		{"empty code", "a<code></code>b", "ab"},
		{"adjacent code elements join", "<code>a</code><span><code>b</code></span>", "`ab`"},
		{"code elements separated by a space", "<code>a</code> <code>b</code>", "`a` `b`"},
		{"code before strong code", "<code>a</code><b><code>b</code></b>", "`a`**`b`**"},
		{"strong code before code", "<b><code>a</code></b><code>b</code>", "**`a`**`b`"},
		{"code elements around an empty strong element", "<code>a</code><b></b><code>b</code>", "`ab`"},
		{"code elements around a link without a target", "<code>a</code><a></a><code>b</code>", "`ab`"},
		{"code elements around a stray end tag", "<code>a</code></b><code>b</code>", "`ab`"},
		{"strong code before a link", `<b>x<code>a</code></b><a href="https://example.com">y</a>`, "**x`a`**[y](https://example.com)"},
		{"code inside strong text before more text", "<b><code>a</code></b>c", "**`a`**c"},
		{"link around code", `<a href="https://example.com"><code>f()</code></a>`, "[`f()`](https://example.com)"},

		{"asterisks between numbers", "2 * 3 * 4", `2 \* 3 \* 4`},
		{"underscores inside a word", "my_container_name", "my_container_name"},
		{"underscores around a word", "_x_ and a_ _b", `\_x\_ and a\_ \_b`},
		{"underscore before punctuation", "a_.", `a\_.`},
		{"backslash", `a\b`, `a\\b`},
		{"brackets", "[x]", `\[x\]`},
		{"backticks", "`x`", "\\`x\\`"},
		{"angle brackets", "&lt;script&gt;", `\<script>`},
		{"ampersand before a word", "a&amp;b &amp;copy; &amp;#38;", `a\&b \&copy; \&#38;`},
		{"ampersand alone", "a &amp; b&amp;", `a & b\&`},
		{"ampersand before a word in the next element", "a&amp;<span>copy;</span>", `a\&copy;`},
		{"exclamation mark ending text", "wow!", `wow\!`},
		{"exclamation mark before a link", `wow!<a href="https://example.com">y</a>`, `wow\![y](https://example.com)`},
		{"exclamation mark inside text", "a!b", "a!b"},
		{"number sign starting a line", "# x", `\# x`},
		{"number sign inside a line", "a # b", "a # b"},
		{"number starting a line", "1. x<br>22) y", "1\\. x\n22\\) y"},
		{"number split across tags starting a line", "1<span>. x</span>", `1\. x`},
		{"number inside a line", "a 1. b", "a 1. b"},
		{"dash starting a line", "- x", `\- x`},
		{"dash inside a line", "a - b", "a - b"},
		{"plus sign starting a line", "+ x", `\+ x`},
		{"quote mark starting a line", "&gt; x", `\> x`},
		{"quote mark inside a line", "a &gt; b", "a > b"},
		{"equals signs under a line", "a<br>==", "a\n\\=="},
		{"tildes starting a line", "~~~", `\~~~`},
		{"line start after a line break", "a<br># b", "a\n\\# b"},

		{"paragraphs", "<p>A</p><p>B</p>", "A\n\nB"},
		{"line break", "a<br>b", "a\nb"},
		{"line break alone", "<br>", ""},
		{"divs take a line each", "<div>a</div><div>b</div>", "a\nb"},
		{"horizontal rule separates blocks", "<p>a</p><hr><p>b</p>", "a\n\nb"},
		{"horizontal rule alone", "<hr>", ""},
		{"every heading level", "<h1>A</h1><h2>B</h2><h3>C</h3><h4>D</h4><h5>E</h5><h6>F</h6>", "# A\n\n## B\n\n### C\n\n#### D\n\n##### E\n\n###### F"},
		{"heading before a paragraph", "<h1>Title</h1><p>Body</p>", "# Title\n\nBody"},
		{"heading with formatted text", "<h1><strong>Title</strong></h1>", "# **Title**"},
		{"heading holding number signs", "<h2>a #</h2>", `## a \#`},
		{"empty heading", "<h1></h1><p>a</p>", "a"},
		{"heading in a table cell", "<table><tr><td><h1>a</h1></td><td>b</td></tr></table>", "a\tb"},

		{"unordered list", "<ul><li>A</li><li>B</li></ul>", "- A\n- B"},
		{"ordered list", "<ol><li>A</li><li>B</li></ol>", "1. A\n2. B"},
		{"ordered list with a start", `<ol start="5"><li>A</li><li>B</li></ol>`, "5. A\n6. B"},
		{"nested list", "<ul><li>A<ul><li>B</li><li>C</li></ul></li><li>D</li></ul>", "- A\n  - B\n  - C\n- D"},
		{"unordered list inside an ordered list", "<ol><li>A<ul><li>B</li></ul></li></ol>", "1. A\n   - B"},
		{"list starting a list item", "<ul><li><ul><li>B</li></ul></li></ul>", "- - B"},
		{"list item with two lines", "<ul><li>A<br>B</li><li>C</li></ul>", "- A\n  B\n- C"},
		{"list item holding paragraphs", "<ol><li><p>a</p><p>b</p></li><li>c</li></ol>", "1. a\n\n   b\n\n2. c"},
		{"list item starting with a dash", "<ul><li>- x</li></ul>", `- \- x`},
		{"list item outside a list", "<li>A</li>", "- A"},
		{"list items without end tags", "<ul><li>A<li>B</ul>", "- A\n- B"},
		{"ordered list numbered past nine digits", `<ol start="1234567890"><li>a<p>b</p></li></ol>`, "1234567890. a\n\nb"},
		{"list between paragraphs", "<p>a</p><ul><li>b</li></ul><p>c</p>", "a\n\n- b\n\nc"},
		{"unordered lists side by side", "<ul><li>a</li></ul><ul><li>b</li></ul><ul><li>c</li></ul>", "- a\n\n* b\n\n- c"},
		{"ordered lists side by side", "<ol><li>a</li></ol><ol><li>b</li></ol>", "1. a\n\n1) b"},
		{"lists of two kinds side by side", "<ul><li>a</li></ul><ol><li>b</li></ol>", "- a\n\n1. b"},
		{"lists separated by text", "<ul><li>a</li></ul>b<ul><li>c</li></ul>", "- a\n\nb\n\n- c"},
		{"text after a nested list", "<ul><li>a<ul><li>b</li></ul>c</li></ul>", "- a\n  - b\n\n  c"},
		{"text after a list item outside a list", "<li>a</li>b", "- a\n\nb"},
		{"list numbered from 1 after text", "<ul><li>a<ol><li>b</li></ol></li></ul>", "- a\n  1. b"},
		{"list numbered from 3 after text", `<ul><li>a<ol start="3"><li>b</li></ol></li></ul>`, "- a\n\n  3. b"},
		{"list whose first item is empty after text", "<ul><li>a<ol><li></li><li>b</li></ol></li></ul>", "- a\n\n  2. b"},
		{"list numbered from 3 after text in a blockquote", `<ul><li><blockquote>a<ol start="3"><li>b</li></ol></blockquote></li></ul>`, "- > a\n  >\n  > 3. b"},
		{"list numbered from 3 after a nested list", `<ul><li>a<ul><li>b</li></ul><ol start="3"><li>c</li></ol></li></ul>`, "- a\n  - b\n  3. c"},
		{"list numbered from 3 starting a list item", `<ul><li>a</li><li><ol start="3"><li>b</li></ol></li></ul>`, "- a\n- 3. b"},
		{"empty list between lists", "<ul><li>a</li></ul><ul></ul><ul><li>b</li></ul>", "- a\n\n* b"},
		{"empty list between lists of two kinds", "<ul><li>a</li></ul><ol><li></li></ol><ul><li>b</li></ul>", "- a\n\n* b"},

		{"blockquote", "<blockquote>quoted</blockquote>", "> quoted"},
		{"blockquote holding paragraphs", "<blockquote><p>a</p><p>b</p></blockquote>", "> a\n>\n> b"},
		{"nested blockquote", "<blockquote>a<blockquote>b</blockquote></blockquote>", "> a\n>\n> > b"},
		{"blockquotes side by side", "<blockquote>a</blockquote><blockquote>b</blockquote>", "> a\n\n> b"},
		{"blockquotes side by side inside a blockquote", "<blockquote><blockquote>a</blockquote><blockquote>b</blockquote></blockquote>", "> > a\n>\n> > b"},
		{"blockquotes side by side inside a list item", "<ul><li><blockquote>a</blockquote><blockquote>b</blockquote></li></ul>", "- > a\n\n  > b"},
		{"list inside a blockquote", "<blockquote><ul><li>a</li></ul></blockquote>", "> - a"},
		{"blockquote inside a list item", "<ul><li><blockquote>x</blockquote></li></ul>", "- > x"},
		{"blockquote holding paragraphs inside a list item", "<ul><li><blockquote><p>a</p><p>b</p></blockquote></li></ul>", "- > a\n  >\n  > b"},

		{"preformatted text", "<pre>a\n  b</pre>", "```\na\n  b\n```"},
		{"preformatted code", "<p>run</p><pre><code>go test\n</code></pre><p>done</p>", "run\n\n```\ngo test\n```\n\ndone"},
		{"preformatted text keeps markup characters", "<pre>*a* &lt;b&gt; \\</pre>", "```\n*a* <b> \\\n```"},
		{"preformatted text holding a fence", "<pre>```\nx</pre>", "````\n```\nx\n````"},
		{"preformatted text holding formatted text", "<pre><b>x</b> <a href=\"https://example.com\">y</a></pre>", "```\nx y\n```"},
		{"empty preformatted text", "a<pre>\n</pre>b", "a\n\nb"},
		{"preformatted text without an end tag", "<pre>a", "```\na\n```"},
		{"preformatted text holding line breaks and an image", `<pre>a<br>b<img alt="c"></pre>`, "```\na\nbc\n```"},
		{"preformatted text holding blocks", "<pre><p>a</p>b<pre>c</pre>d</pre>", "```\na\n\nb\n\nc\n\nd\n```"},
		{"preformatted text inside a list item", "<ul><li>run<pre>go test</pre></li></ul>", "- run\n\n  ```\n  go test\n  ```"},
		{"preformatted text inside a blockquote", "<blockquote><pre>a\n\nb</pre></blockquote>", "> ```\n> a\n> \n> b\n> ```"},
		{"preformatted text after strong text", "<b>a<pre>b</pre>c</b>", "**a**\n\n```\nb\n```\n\n**c**"},

		{"link", `<a href="http://example.com">link</a>`, "[link](http://example.com)"},
		{"link in single quotes", `<a href='http://example.com'>link</a>`, "[link](http://example.com)"},
		{"link with formatted text", `<a href="http://example.com"><strong>bold</strong> link</a>`, "[**bold** link](http://example.com)"},
		{"link keeps the case of its target", `<a href="http://example.com/Path?Token=Abc">link</a>`, "[link](http://example.com/Path?Token=Abc)"},
		{"link without a target", "<a>link</a>", "link"},
		{"link to a place in the page", `<a href="#top">up</a>`, "up"},
		{"link with a relative target", `<a href="/docs">a</a> <a href="docs?x=1">b</a> <a href="//example.com">c</a>`, "a b c"},
		{"link with a mail target", `<a href="mailto:a@example.com">mail</a>`, "[mail](mailto:a@example.com)"},
		{"link to a script", `<a href="javascript:alert(1)">x</a>`, "x"},
		{"link to a script after a control character", `<a href="&#1;javascript:alert(1)">x</a>`, "x"},
		{"link without text", `<a href="https://example.com"></a>`, "[https://example.com](https://example.com)"},
		{"link without an end tag", `<a href="https://example.com">go`, "[go](https://example.com)"},
		{"link with brackets in its text", `<a href="https://example.com">[1]</a>`, `[\[1\]](https://example.com)`},
		{"link whose target holds parentheses", `<a href="https://example.com/Go_(language)">Go</a>`, `[Go](https://example.com/Go_\(language\))`},
		{"link whose target holds a space", `<a href="https://example.com/a b">t</a>`, "[t](<https://example.com/a b>)"},
		{"link whose target holds an entity", `<a href="https://example.com/?a=1&amp;copy=2">t</a>`, `[t](https://example.com/?a=1\&copy=2)`},
		{"link across a line break", `<a href="https://example.com">a<br>b</a>`, "[a](https://example.com)\nb"},
		{"link opened inside a link", `<a href="https://a.example">a<a href="https://b.example">b</a>`, "[a](https://a.example)[b](https://b.example)"},
		{"links separated by a space", `<a href="https://a.example">a</a> <a href="https://b.example">b</a>`, "[a](https://a.example) [b](https://b.example)"},

		{"image", `<img src="https://example.com/a.png" alt="alt text"/>`, "![alt text](https://example.com/a.png)"},
		{"image without alt text", `a<img src="https://example.com/a.png">b`, "a![](https://example.com/a.png)b"},
		{"image without a source", `a<img alt="b">c`, "abc"},
		{"image with a script source", `<img src="javascript:x" alt="a">`, "a"},
		{"image with a relative source", `<img src="/logo.png" alt="a"><img src="logo.png" alt="b"><img src="//example.com/c.png" alt="c">`, "abc"},
		{"image with brackets in its alt text", `<img src="https://example.com/a.png" alt="a]b">`, `![a\]b](https://example.com/a.png)`},
		{"image with padded alt text", `a<img src="https://example.com/a.png" alt=" b ">c`, "a ![b](https://example.com/a.png) c"},
		{"image inside a link", `<a href="https://example.com"><img src="https://example.com/a.png" alt="logo"></a>`, "[![logo](https://example.com/a.png)](https://example.com)"},

		{"table", "<table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>", "A\tB\n1\t2"},
		{"table cell after preformatted text", "<table><tr><td><pre>x</pre></td><td>y</td></tr></table>z", "```\nx\n```\n\ny\n\nz"},
		{"table row starting with an empty cell", "<table><tr><td>1</td></tr><tr><td></td><td>2</td></tr></table>", "1\n2"},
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

// TestHTMLToMarkdownDeepNesting verifies that lists and quotes nested past
// eight levels add no more to a line, which keeps the Markdown in proportion
// to the HTML.
func TestHTMLToMarkdownDeepNesting(t *testing.T) {
	t.Parallel()

	const depth = 50

	lists := htmlToMarkdown(strings.Repeat("<ul><li>x", depth))
	assert.True(t, strings.HasSuffix(lists, "\n"+strings.Repeat("  ", 8)+"- x"), "the deepest item is indented by eight levels")

	quotes := htmlToMarkdown(strings.Repeat("<blockquote>", depth) + "x")
	assert.Equal(t, strings.Repeat("> ", 8)+"x", quotes)
}

// TestMarkdownSyntax verifies that a character the table of Markdown syntax
// leaves out needs no backslash inside a line, so the table can skip the full
// check for it.
func TestMarkdownSyntax(t *testing.T) {
	t.Parallel()

	for char := range 256 {
		if markdownSyntax[char] {
			continue
		}

		writer := markdownWriter{lineStart: false}
		run := []byte{'a', byte(char), 'a'}

		assert.False(t, writer.needsEscape(run, 1), "character %q", rune(char))
	}
}

// TestHasScheme checks the scheme rule that decides whether a link's target
// is relative, at the characters RFC 3986 allows in a scheme.
func TestHasScheme(t *testing.T) {
	t.Parallel()

	tests := []struct {
		target string
		want   bool
	}{
		{"https://example.com", true},
		{"mailto:a@example.com", true},
		{"a+b.c-1:x", true},
		{"z:", true},
		{"", false},
		{":x", false},
		{"1a:x", false},
		{"/a:b", false},
		{"a/b:c", false},
		{"a b:c", false},
		{"//example.com", false},
		{"logo.png", false},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, hasScheme([]byte(tt.target)))
		})
	}
}
