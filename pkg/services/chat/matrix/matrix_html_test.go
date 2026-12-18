package matrix

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFitMarkdownHTML verifies the images and nesting of rendered Markdown.
//
// An image without an mxc:// source becomes a link, and HTML nested deeper than
// the Matrix limit is reported.
func TestFitMarkdownHTML(t *testing.T) {
	t.Parallel()

	// tests lists rendered HTML with the HTML to expect and whether it fits.
	tests := []struct {
		name     string
		rendered string
		want     string
		wantFits bool
	}{
		{name: "no images", rendered: "<p><b>a</b></p>", want: "<p><b>a</b></p>", wantFits: true},
		{
			name:     "image from a URL",
			rendered: `<p>see <img src="https://example.com/a.png?x=1&amp;y=2" alt="the chart"></p>`,
			want:     `<p>see <a href="https://example.com/a.png?x=1&amp;y=2">the chart</a></p>`,
			wantFits: true,
		},
		{
			name:     "image without alt text",
			rendered: `<img src="https://example.com/a.png" alt="">`,
			want:     `<a href="https://example.com/a.png">https://example.com/a.png</a>`,
			wantFits: true,
		},
		{name: "image without a source", rendered: `<img src="" alt="a &lt; b">`, want: "a &lt; b", wantFits: true},
		{
			name:     "matrix content image",
			rendered: `<img src="mxc://example.com/abc" alt="logo">`,
			want:     `<img src="mxc://example.com/abc" alt="logo">`,
			wantFits: true,
		},
		{
			name:     "at the nesting limit",
			rendered: strings.Repeat("<blockquote>", maxNesting) + "x<br><hr>" + strings.Repeat("</blockquote>", maxNesting),
			want:     strings.Repeat("<blockquote>", maxNesting) + "x<br><hr>" + strings.Repeat("</blockquote>", maxNesting),
			wantFits: true,
		},
		{
			name:     "more tags than the limit side by side",
			rendered: strings.Repeat("<p>a</p>", maxNesting+1),
			want:     strings.Repeat("<p>a</p>", maxNesting+1),
			wantFits: true,
		},
		{
			name:     "past the nesting limit without end tags",
			rendered: strings.Repeat("<blockquote>", maxNesting+1) + "x",
			want:     "",
			wantFits: false,
		},
		{
			name:     "past the nesting limit",
			rendered: strings.Repeat("<blockquote>", maxNesting+1) + "x" + strings.Repeat("</blockquote>", maxNesting+1),
			want:     "",
			wantFits: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, fits := fitMarkdownHTML(tt.rendered)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantFits, fits)
		})
	}
}

// TestOnlyParagraphs verifies which HTML is taken to need no formatting.
func TestOnlyParagraphs(t *testing.T) {
	t.Parallel()

	// tests lists HTML with whether it holds only paragraphs and line breaks.
	tests := []struct {
		name      string
		formatted string
		want      bool
	}{
		{name: "text", formatted: "Disk full", want: true},
		{name: "paragraphs and breaks", formatted: "<p>a<br>\nb</p>\n<P class=\"x\">c</P><br/>", want: true},
		{name: "text with a less-than sign", formatted: "a < b and a <1", want: true},
		{name: "comment", formatted: "a<!-- c -->b", want: true},
		{name: "list", formatted: "<ul>\n<li>a</li>\n</ul>", want: false},
		{name: "emphasis", formatted: "<p><em>a</em></p>", want: false},
		{name: "pre", formatted: "<pre><code>x</code></pre>", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, onlyParagraphs(tt.formatted))
		})
	}
}
