package matrix

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAPIResErrorMessage verifies that a Matrix API error reports its message,
// whatever its error code.
func TestAPIResErrorMessage(t *testing.T) {
	t.Parallel()

	// tests lists API errors with the message each should report.
	tests := []struct {
		name string
		err  *apiResError
		want string
	}{
		{name: "message and code", err: &apiResError{Message: "test error message", Code: "M_UNKNOWN"}, want: "test error message"},
		{name: "code only", err: &apiResError{Code: "M_NOT_FOUND"}, want: ""},
		{name: "message only", err: &apiResError{Message: "custom error"}, want: "custom error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}

// TestNewMessageEvent verifies the event content for each format, with and
// without a title.
func TestNewMessageEvent(t *testing.T) {
	t.Parallel()

	// tests lists titles, messages, and formats with the content to expect.
	tests := []struct {
		name    string
		title   string
		message string
		written messageFormat
		want    apiReqSend
	}{
		{name: "text", message: "Hello world", want: apiReqSend{Body: "Hello world"}},
		{name: "text with a title", title: "Alert", message: "Hello world", want: apiReqSend{Body: "Alert\n\nHello world"}},
		{name: "text with a padded title", title: "  Alert  ", message: "Hello world", want: apiReqSend{Body: "Alert\n\nHello world"}},
		{name: "text with a blank title", title: "   ", message: "Hello world", want: apiReqSend{Body: "Hello world"}},
		{name: "text that holds markup", title: "T", message: "a <b>b</b> &amp; c", want: apiReqSend{Body: "T\n\na <b>b</b> &amp; c"}},
		{name: "text with line breaks", title: "Alert", message: "Line1\nLine2", want: apiReqSend{Body: "Alert\n\nLine1\nLine2"}},
		{name: "text with a title alone", title: "Alert", want: apiReqSend{Body: "Alert\n\n"}},
		{name: "text without a title or message", want: apiReqSend{Body: ""}},
		{
			name:    "html",
			message: `<p>Disk at <b>92%</b>, see <a href="https://example.com/d">the dashboard</a>.</p>`,
			written: FormatHTML,
			want: apiReqSend{
				Body:          "Disk at 92%, see the dashboard (https://example.com/d).",
				FormattedBody: `<p>Disk at <b>92%</b>, see <a href="https://example.com/d">the dashboard</a>.</p>`,
			},
		},
		{
			name:    "html with a title",
			title:   " Jobs ",
			message: "<ul><li>a</li><li>b</li></ul>",
			written: FormatHTML,
			want:    apiReqSend{Body: "Jobs\n\n- a\n- b", FormattedBody: "<h1>Jobs</h1><ul><li>a</li><li>b</li></ul>"},
		},
		{
			name:    "html with a title that holds markup",
			title:   `a  < b & "c"`,
			message: "<b>ok</b>",
			written: FormatHTML,
			want:    apiReqSend{Body: "a  < b & \"c\"\n\nok", FormattedBody: "<h1>a  &lt; b &amp; &#34;c&#34;</h1><b>ok</b>"},
		},
		{name: "html without tags", message: "Disk full", written: FormatHTML, want: apiReqSend{Body: "Disk full"}},
		{
			name:    "html without tags with a title",
			title:   "Alert",
			message: "<p>Disk full</p>",
			written: FormatHTML,
			want:    apiReqSend{Body: "Alert\n\nDisk full", FormattedBody: "<h1>Alert</h1><p>Disk full</p>"},
		},
		{name: "html with a title alone", title: "Alert", written: FormatHTML, want: apiReqSend{Body: "Alert\n\n"}},
		{name: "html without a title or message", written: FormatHTML, want: apiReqSend{Body: ""}},
		{
			name:    "markdown",
			message: "Disk at **92%**, see [the dashboard](https://example.com/d).",
			written: FormatMarkdown,
			want: apiReqSend{
				Body:          "Disk at 92%, see the dashboard (https://example.com/d).",
				FormattedBody: `<p>Disk at <strong>92%</strong>, see <a href="https://example.com/d">the dashboard</a>.</p>`,
			},
		},
		{
			name:    "markdown with a title",
			title:   " Jobs <2> ",
			message: "- a\n- **b**",
			written: FormatMarkdown,
			want: apiReqSend{
				Body:          "Jobs <2>\n\n- a\n- b",
				FormattedBody: "<h1>Jobs &lt;2&gt;</h1><ul>\n<li>a</li>\n<li><strong>b</strong></li>\n</ul>",
			},
		},
		{
			name:    "markdown without formatting",
			message: "Updated my_container_name\nand restarted it.\n",
			written: FormatMarkdown,
			want:    apiReqSend{Body: "Updated my_container_name\nand restarted it."},
		},
		{name: "html of paragraphs", message: "<p>Disk full</p>", written: FormatHTML, want: apiReqSend{Body: "Disk full"}},
		{
			name:    "markdown list",
			message: "- a\n- b",
			written: FormatMarkdown,
			want:    apiReqSend{Body: "- a\n- b", FormattedBody: "<ul>\n<li>a</li>\n<li>b</li>\n</ul>"},
		},
		{
			name:    "markdown quote",
			message: "> quoted",
			written: FormatMarkdown,
			want:    apiReqSend{Body: "> quoted", FormattedBody: "<blockquote>\n<p>quoted</p>\n</blockquote>"},
		},
		{
			name:    "markdown image",
			message: "![logo](https://example.com/l.png)",
			written: FormatMarkdown,
			want:    apiReqSend{Body: "logo (https://example.com/l.png)", FormattedBody: `<p><a href="https://example.com/l.png">logo</a></p>`},
		},
		{
			name:    "markdown nested too deep",
			message: strings.Repeat("> ", maxNesting) + "deep",
			written: FormatMarkdown,
			want:    apiReqSend{Body: strings.Repeat("> ", 8) + "deep"},
		},
		{
			name:    "markdown image nested too deep",
			message: strings.Repeat("> ", maxNesting) + "![logo](https://example.com/l.png)",
			written: FormatMarkdown,
			want:    apiReqSend{Body: strings.Repeat("> ", 8) + "logo (https://example.com/l.png)"},
		},
		{
			name:    "markdown autolink inside a link",
			message: "[a <https://x.example> b](https://y.example)",
			written: FormatMarkdown,
			want: apiReqSend{
				Body:          "a https://x.example b (https://y.example)",
				FormattedBody: `<p><a href="https://y.example">a https://x.example b</a></p>`,
			},
		},
		{
			name:    "markdown relative link",
			message: "see [the docs](docs/a.html)",
			written: FormatMarkdown,
			want:    apiReqSend{Body: "see the docs"},
		},
		{name: "markdown with a title alone", title: "Alert", written: FormatMarkdown, want: apiReqSend{Body: "Alert\n\n"}},
		{name: "markdown without a title or text", message: "  ", written: FormatMarkdown, want: apiReqSend{Body: "  "}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, newMessageEvent(tt.title, tt.message, tt.written))
		})
	}
}

// TestAPIReqSendEncode verifies the JSON of a message event.
//
// A plain text event holds the message type and the body. An event with a
// formatted body also names the HTML format. An invalid byte becomes U+FFFD.
func TestAPIReqSendEncode(t *testing.T) {
	t.Parallel()

	// tests lists event contents with the JSON to expect.
	tests := []struct {
		name  string
		event apiReqSend
		want  string
	}{
		{name: "plain text", event: apiReqSend{Body: "Hello"}, want: `{"msgtype":"m.text","body":"Hello"}`},
		{name: "empty", event: apiReqSend{}, want: `{"msgtype":"m.text","body":""}`},
		{
			name:  "formatted",
			event: apiReqSend{Body: "Hello", FormattedBody: "<b>Hello</b>"},
			want:  `{"msgtype":"m.text","body":"Hello","format":"org.matrix.custom.html","formatted_body":"<b>Hello</b>"}`,
		},
		{
			name:  "escaped characters",
			event: apiReqSend{Body: "a\n\"b\"\\\x00", FormattedBody: `<a href="x">é</a>`},
			want: `{"msgtype":"m.text","body":"a\n\"b\"\\\u0000","format":"org.matrix.custom.html",` +
				`"formatted_body":"<a href=\"x\">é</a>"}`,
		},
		{name: "invalid byte", event: apiReqSend{Body: "a\xffb"}, want: "{\"msgtype\":\"m.text\",\"body\":\"a\ufffdb\"}"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, string(tt.event.encode()))
		})
	}
}

// TestAPIReqSendEncodeAllocations verifies that an event is encoded into one
// buffer, with room for the line breaks after a title and for the quotes of a
// formatted body.
func TestAPIReqSendEncodeAllocations(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	// tests lists the event contents to encode.
	tests := []struct {
		name  string
		event apiReqSend
	}{
		{name: "text with a title", event: newMessageEvent("Alert", "Disk at 92%", FormatText)},
		{name: "html with a title", event: newMessageEvent("Alert", `<a href="https://example.com/d">92%</a>`, FormatHTML)},
	}

	for _, tt := range tests {
		allocs := testing.AllocsPerRun(100, func() { _ = tt.event.encode() })

		assert.InDelta(t, 1, allocs, 0, tt.name)
	}
}
