package matrix

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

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
