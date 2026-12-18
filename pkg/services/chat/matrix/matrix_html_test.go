package matrix

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFitMarkdownHTML verifies the links, images, and nesting of rendered
// Markdown.
//
// A link to a target Matrix does not allow becomes its text. An image without an
// mxc:// source becomes a link, or its alt text where it cannot be one. HTML
// nested deeper than the Matrix limit is reported, with the links it holds.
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
			want:     strings.Repeat("<blockquote>", maxNesting+1) + "x",
			wantFits: false,
		},
		{
			name:     "past the nesting limit",
			rendered: strings.Repeat("<blockquote>", maxNesting+1) + "x" + strings.Repeat("</blockquote>", maxNesting+1),
			want:     strings.Repeat("<blockquote>", maxNesting+1) + "x" + strings.Repeat("</blockquote>", maxNesting+1),
			wantFits: false,
		},
		{
			name:     "image link past the nesting limit",
			rendered: strings.Repeat("<blockquote>", maxNesting) + `<img src="https://example.com/a.png" alt="a">`,
			want:     strings.Repeat("<blockquote>", maxNesting) + `<a href="https://example.com/a.png">a</a>`,
			wantFits: false,
		},
		{
			name:     "allowed links",
			rendered: `<p><a href="https://example.com/">a</a> <a href="MAILTO:x@example.com" title="t">b</a></p>`,
			want:     `<p><a href="https://example.com/">a</a> <a href="MAILTO:x@example.com" title="t">b</a></p>`,
			wantFits: true,
		},
		{
			name:     "relative link",
			rendered: `<p><a href="docs/a.html">the <em>docs</em></a> and <a href="">more</a></p>`,
			want:     `<p>the <em>docs</em> and more</p>`,
			wantFits: true,
		},
		{
			name:     "link with another scheme",
			rendered: `<p><a href="gopher://example.com/">a</a><img src="https://example.com/b.png" alt="b"></p>`,
			want:     `<p>a<a href="https://example.com/b.png">b</a></p>`,
			wantFits: true,
		},
		{
			name:     "image from a data URL",
			rendered: `<img src="data:image/png;base64,AAAA" alt="pixel">`,
			want:     "pixel",
			wantFits: true,
		},
		{
			name:     "image inside a link",
			rendered: `<a href="https://example.com/"><img src="https://example.com/a.png" alt="a &amp; b"></a>`,
			want:     `<a href="https://example.com/">a &amp; b</a>`,
			wantFits: true,
		},
		{
			name:     "image after a link",
			rendered: `<a href="https://example.com/">a</a><img src="https://example.com/b.png" alt="b">`,
			want:     `<a href="https://example.com/">a</a><a href="https://example.com/b.png">b</a>`,
			wantFits: true,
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

// TestAllowedLinkTarget verifies which link targets Matrix allows.
func TestAllowedLinkTarget(t *testing.T) {
	t.Parallel()

	// tests lists link targets with whether Matrix allows them.
	tests := []struct {
		target string
		want   bool
	}{
		{target: "https://example.com/", want: true},
		{target: "HTTP://example.com/", want: true},
		{target: "ftp://example.com/a", want: true},
		{target: "mailto:a@example.com", want: true},
		{target: "magnet:?xt=urn:btih:abc", want: true},
		{target: "", want: false},
		{target: "docs/a.html", want: false},
		{target: "/a:b", want: false},
		{target: "#top", want: false},
		{target: "gopher://example.com/", want: false},
		{target: "data:image/png;base64,AAAA", want: false},
		{target: "https", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, allowedLinkTarget(tt.target))
		})
	}
}

// TestLinksAllowed verifies the scan of rendered Markdown for link targets
// Matrix does not allow.
func TestLinksAllowed(t *testing.T) {
	t.Parallel()

	// tests lists rendered HTML with whether all its link targets are allowed.
	tests := []struct {
		name     string
		rendered string
		want     bool
	}{
		{name: "no links", rendered: "<p>a</p>", want: true},
		{name: "allowed links", rendered: `<a href="https://a.example/">a</a><a href="mailto:b@example.com">b</a>`, want: true},
		{name: "relative link after an allowed one", rendered: `<a href="https://a.example/">a</a><a href="b">b</a>`, want: false},
		{name: "escaped scheme", rendered: `<a href="&#104;ttps://a.example/">a</a>`, want: true},
		{name: "unclosed target", rendered: `<a href="https://a.example/`, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, linksAllowed(tt.rendered))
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
