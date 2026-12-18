package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvertFormatMarkdownToHTML verifies the HTML that Markdown renders to.
//
// The rows cover the constructs a notification uses and each departure from
// CommonMark that [ConvertFormat] lists.
func TestConvertFormatMarkdownToHTML(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the HTML each should render to.
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "heading", input: "# Heading", want: "<h1>Heading</h1>"},
		{name: "underlined heading", input: "Title\n---", want: "<h2>Title</h2>"},
		{name: "bold", input: "**bold**", want: "<p><strong>bold</strong></p>"},
		{name: "italic", input: "*italic* and _italic_", want: "<p><em>italic</em> and <em>italic</em></p>"},
		{name: "underscores inside a word", input: "my_container_name updated", want: "<p>my_container_name updated</p>"},
		{name: "code span", input: "`a < b`", want: "<p><code>a &lt; b</code></p>"},
		{name: "fenced code", input: "```\nx := 1\n```", want: "<pre><code>x := 1\n</code></pre>"},
		{name: "link", input: "[report](https://example.com/r)", want: `<p><a href="https://example.com/r">report</a></p>`},
		{name: "reference link", input: "[report][r]\n\n[r]: https://example.com/r", want: `<p><a href="https://example.com/r">report</a></p>`},
		{name: "autolink", input: "<https://example.com>", want: `<p><a href="https://example.com">https://example.com</a></p>`},
		{name: "image", input: "![alt](https://example.com/a.png)", want: `<p><img src="https://example.com/a.png" alt="alt"></p>`},
		{name: "bullet list", input: "- one\n- two", want: "<ul>\n<li>one</li>\n<li>two</li>\n</ul>"},
		{name: "ordered list", input: "1. one\n2. two", want: "<ol>\n<li>one</li>\n<li>two</li>\n</ol>"},
		{name: "block quote", input: "> quoted", want: "<blockquote>\n<p>quoted</p>\n</blockquote>"},
		{name: "thematic break", input: "---", want: "<hr>"},
		{name: "paragraphs", input: "one\n\ntwo", want: "<p>one</p>\n<p>two</p>"},
		{name: "line break", input: "Line 1\nLine 2", want: "<p>Line 1<br>\nLine 2</p>"},
		{name: "inline html", input: "Tag <latest> and <b>x</b>", want: "<p>Tag &lt;latest&gt; and &lt;b&gt;x&lt;/b&gt;</p>"},
		{name: "html block", input: "<div>\nblock\n</div>", want: "<p>&lt;div&gt;<br>\nblock<br>\n&lt;/div&gt;</p>"},
		{name: "script autolink", input: "<javascript:alert(1)>", want: `<p><a href="">javascript:alert(1)</a></p>`},
		{name: "data image", input: "![a](data:image/png;base64,AA)", want: `<p><img src="data:image/png;base64,AA" alt="a"></p>`},
		{name: "data image without a parameter", input: "![a](data:image/png,AA)", want: `<p><img src="" alt="a"></p>`},
		{name: "script link", input: "[x](javascript:alert(1))", want: `<p><a href="">x</a></p>`},
		{name: "whitespace", input: "   ", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "markdown", "html")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
