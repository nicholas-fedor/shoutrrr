package matrix

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	nethtml "golang.org/x/net/html"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
)

// messageEventJSON declares the members of a message event for json.Marshal,
// as the Matrix specification names them.
type messageEventJSON struct {
	// MsgType is the message type.
	MsgType string `json:"msgtype"`
	// Body is the plain body.
	Body string `json:"body"`
	// Format is the format of the formatted body.
	Format string `json:"format,omitempty"`
	// FormattedBody is the formatted body.
	FormattedBody string `json:"formatted_body,omitempty"`
}

// FuzzAPIReqSendEncode checks that a message event encodes to the bytes
// json.Marshal writes for the same members.
//
// The seed corpus holds:
//   - a plain text event and an empty one
//   - an event with a formatted body
//   - quotes, a backslash, line breaks, and a control character
//   - HTML with attributes, which JSON does not escape beyond their quotes
//   - text outside ASCII, the line separator U+2028, and an invalid byte
//   - text long enough to outgrow the room kept for escaped characters
func FuzzAPIReqSendEncode(f *testing.F) {
	f.Add("Hello", "")
	f.Add("", "")
	f.Add("Hello", "<b>Hello</b>")
	f.Add("a\n\"b\"\\\r\t\x00\x1f", "")
	f.Add("the report (https://example.com/r)", `<a href="https://example.com/r">the report</a> &amp; <br>`)
	f.Add("é\u2028\xff", "<p>é\u2028\xff</p>")
	f.Add("\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"\"", "\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n")

	f.Fuzz(func(t *testing.T, body, formatted string) {
		members := &messageEventJSON{MsgType: "m.text", Body: body, Format: "", FormattedBody: formatted}
		if formatted != "" {
			members.Format = "org.matrix.custom.html"
		}

		want, err := json.Marshal(members, jsonopts.Default)
		require.NoError(t, err)

		got := apiReqSend{Body: body, FormattedBody: formatted}.encode()

		require.Equal(t, string(want), string(got))
	})
}

// FuzzNewMessageEvent checks the formatted body of any Markdown message against
// the limits the Matrix specification sets.
//
// Every image has an mxc:// source, and every link a target Matrix allows. No
// link holds another or ends without one, and no tag nests deeper than the limit.
//
// The seed corpus holds images from a URL, from Matrix content, from a data URL,
// without a source, and inside a link, a relative link, autolinks inside links,
// nested quotes and lists, an image at the nesting limit, and plain paragraphs.
func FuzzNewMessageEvent(f *testing.F) {
	f.Add("![a](https://example.com/a.png) ![b](mxc://example.com/b) ![c](javascript:x) ![](https://example.com/d)")
	f.Add(strings.Repeat("> ", 101) + "x")
	f.Add(strings.Repeat("- ", 60) + "x\n\n" + strings.Repeat("  ", 60) + "1. y")
	f.Add("one\ntwo\n\nthree")
	f.Add("[![a](https://example.com/a.png)](https://example.com/) [b](docs/b) ![c](data:image/png;base64,AAAA)")
	f.Add(strings.Repeat("> ", 100) + "![a](https://example.com/a.png)")
	f.Add("[a <https://x.example> b](https://y.example) [c <https://x.example> d](docs/y)")

	f.Fuzz(func(t *testing.T, message string) {
		event := newMessageEvent("", message, FormatMarkdown)
		tokenizer := nethtml.NewTokenizer(strings.NewReader(event.FormattedBody))
		depth, inLink := 0, false

		for kind := tokenizer.Next(); kind != nethtml.ErrorToken; kind = tokenizer.Next() {
			token := tokenizer.Token()

			switch {
			case token.Data == "img":
				for _, attr := range token.Attr {
					if attr.Key == "src" {
						require.True(t, strings.HasPrefix(attr.Val, "mxc://"), "image source %q", attr.Val)
					}
				}
			case kind == nethtml.StartTagToken && token.Data == "a":
				require.False(t, inLink, "link inside a link in %q", message)

				inLink = true

				for _, attr := range token.Attr {
					if attr.Key == "href" {
						require.True(t, allowedLinkTarget(attr.Val), "link target %q", attr.Val)
					}
				}

				depth++
				require.LessOrEqual(t, depth, maxNesting, "nesting in %q", message)
			case kind == nethtml.StartTagToken && token.Data != "br" && token.Data != "hr":
				depth++
				require.LessOrEqual(t, depth, maxNesting, "nesting in %q", message)
			case kind == nethtml.EndTagToken:
				if token.Data == "a" {
					require.True(t, inLink, "link end tag without a link in %q", message)

					inLink = false
				}

				depth--
			default:
			}
		}
	})
}
