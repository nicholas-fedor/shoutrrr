package matrix

import (
	"html"
	"slices"
	"strings"

	nethtml "golang.org/x/net/html"
)

// htmlFitter writes rendered Markdown again as the HTML that the Matrix
// specification lets a formatted body hold.
type htmlFitter struct {
	// out holds the HTML written so far.
	out strings.Builder
	// openLinks lists the links that are open, innermost last, each with
	// whether its tags were written.
	openLinks []bool
	// depth is how many tags are open.
	depth int
	// deepest is the most tags that were open at once.
	deepest int
}

// maxNesting is the deepest the Matrix specification lets the tags of a
// formatted body nest.
const maxNesting = 100

// linkSchemes lists the URL schemes the Matrix specification lets a link
// target use.
var linkSchemes = []string{"https", "http", "ftp", "mailto", "magnet"}

// fitMarkdownHTML makes the HTML that Markdown renders to fit the tags and
// attributes the Matrix specification lets a formatted body hold.
//
// A link whose target is not an absolute URL with a scheme the specification
// allows becomes its text. An image whose source is not an mxc:// URL becomes a
// link to its source, with its alt text, or the source when it has none, as the
// link's text. A link or image inside a link, which HTML does not allow, becomes
// its text or alt text, and so does an image whose source cannot be a link.
//
// Parameters:
//   - rendered: the HTML that the Markdown renders to.
//
// Returns:
//   - string: the fitted HTML.
//   - bool: false when its tags nest deeper than the specification allows.
func fitMarkdownHTML(rendered string) (string, bool) {
	// A tag can only nest deeper than the limit when there are more tags than
	// the limit, so most messages need no reading.
	if !strings.Contains(rendered, "<img") && strings.Count(rendered, "<") <= maxNesting && linksFit(rendered) {
		return rendered, true
	}

	tokenizer := nethtml.NewTokenizer(strings.NewReader(rendered))
	fitter := htmlFitter{out: strings.Builder{}, depth: 0, deepest: 0, openLinks: nil}

	fitter.out.Grow(len(rendered))

	for {
		kind := tokenizer.Next()

		switch kind {
		case nethtml.ErrorToken:
			return fitter.out.String(), fitter.deepest <= maxNesting
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			name, hasAttr := tokenizer.TagName()

			switch string(name) {
			case "img":
				fitter.image(tokenizer, hasAttr)

				continue
			case "a":
				if !fitter.link(tokenizer, hasAttr) {
					continue
				}
			case "br", "hr":
			default:
				if kind == nethtml.StartTagToken {
					fitter.open()
				}
			}
		case nethtml.EndTagToken:
			if name, _ := tokenizer.TagName(); string(name) == "a" && !fitter.closeLink() {
				continue
			}

			fitter.depth--
		case nethtml.TextToken, nethtml.CommentToken, nethtml.DoctypeToken:
		default:
		}

		fitter.out.Write(tokenizer.Raw())
	}
}

// closeLink reads a link's end tag. An end tag without an open link is left
// out.
//
// Returns:
//   - bool: whether the end tag is written.
func (f *htmlFitter) closeLink() bool {
	last := len(f.openLinks) - 1
	if last < 0 {
		return false
	}

	written := f.openLinks[last]
	f.openLinks = f.openLinks[:last]

	return written
}

// image writes an image tag as the HTML that a Matrix client shows.
//
// Parameters:
//   - tokenizer: the tokenizer, at the image tag.
//   - hasAttr: whether the tag has attributes left to read.
func (f *htmlFitter) image(tokenizer *nethtml.Tokenizer, hasAttr bool) {
	var source, alt string

	for hasAttr {
		var key, value []byte

		key, value, hasAttr = tokenizer.TagAttr()

		switch string(key) {
		case "src":
			source = string(value)
		case "alt":
			alt = string(value)
		default:
		}
	}

	switch {
	case strings.HasPrefix(source, "mxc://"):
		f.out.Write(tokenizer.Raw())
	case len(f.openLinks) > 0 || !allowedLinkTarget(source):
		f.out.WriteString(html.EscapeString(alt))
	default:
		// The link holds its text, so it nests one level deeper than the image.
		f.deepest = max(f.deepest, f.depth+1)

		text := alt
		if text == "" {
			text = source
		}

		f.out.WriteString(`<a href="`)
		f.out.WriteString(html.EscapeString(source))
		f.out.WriteString(`">`)
		f.out.WriteString(html.EscapeString(text))
		f.out.WriteString("</a>")
	}
}

// link reads a link's start tag, and leaves the link's tags out when its target
// is not one the specification allows or a link that is written holds it.
//
// Parameters:
//   - tokenizer: the tokenizer, at the link's start tag.
//   - hasAttr: whether the tag has attributes left to read.
//
// Returns:
//   - bool: whether the start tag is written.
func (f *htmlFitter) link(tokenizer *nethtml.Tokenizer, hasAttr bool) bool {
	target := ""

	for hasAttr {
		var key, value []byte

		key, value, hasAttr = tokenizer.TagAttr()
		if string(key) == "href" {
			target = string(value)
		}
	}

	written := allowedLinkTarget(target) && !slices.Contains(f.openLinks, true)
	f.openLinks = append(f.openLinks, written)

	if written {
		f.open()
	}

	return written
}

// open counts a tag that is opened.
func (f *htmlFitter) open() {
	f.depth++
	f.deepest = max(f.deepest, f.depth)
}

// linksFit reports whether every link in rendered Markdown has a target the
// specification allows and holds no other link.
//
// Parameters:
//   - rendered: the HTML that the Markdown renders to.
//
// Returns:
//   - bool: whether each link fits.
func linksFit(rendered string) bool {
	const linkStart, linkEnd = `<a href="`, "</a>"

	for rest := rendered; ; {
		start := strings.Index(rest, linkStart)
		if start < 0 {
			return true
		}

		rest = rest[start+len(linkStart):]

		end := strings.IndexByte(rest, '"')
		if end < 0 || !allowedLinkTarget(html.UnescapeString(rest[:end])) {
			return false
		}

		closing := strings.Index(rest, linkEnd)
		if next := strings.Index(rest, linkStart); closing < 0 || 0 <= next && next < closing {
			return false
		}

		rest = rest[closing+len(linkEnd):]
	}
}

// allowedLinkTarget reports whether a link target is an absolute URL with a
// scheme the specification allows.
//
// Parameters:
//   - target: the link target.
//
// Returns:
//   - bool: whether a Matrix client keeps the target.
func allowedLinkTarget(target string) bool {
	scheme, _, found := strings.Cut(target, ":")
	if !found {
		return false
	}

	for _, allowed := range linkSchemes {
		if strings.EqualFold(scheme, allowed) {
			return true
		}
	}

	return false
}

// onlyParagraphs reports whether HTML holds no tags but paragraphs and line
// breaks, so its text shows all it says.
//
// Parameters:
//   - formatted: the HTML.
//
// Returns:
//   - bool: whether every tag is p or br.
func onlyParagraphs(formatted string) bool {
	for rest := formatted; ; {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return true
		}

		rest = strings.TrimPrefix(rest[start+1:], "/")

		end := 0
		for end < len(rest) && isTagNameByte(rest[end]) {
			end++
		}

		// A "<" that starts no tag name is text, or a comment that shows nothing.
		if end > 0 && !isDigit(rest[0]) {
			if name := strings.ToLower(rest[:end]); name != "p" && name != "br" {
				return false
			}
		}
	}
}

// isDigit reports whether a byte is an ASCII digit, which cannot start a tag
// name.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - bool: whether it is 0 to 9.
func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

// isTagNameByte reports whether a byte can be part of an HTML tag name.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - bool: whether it is an ASCII letter or digit.
func isTagNameByte(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || isDigit(b)
}
