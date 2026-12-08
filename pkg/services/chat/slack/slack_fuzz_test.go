package slack

import (
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
)

// FuzzCreateJSONPayload checks the attachments of any message against an
// oracle that treats a line [strings.TrimSpace] empties as blank. Seeds hold
// blank lines, CRLF line breaks, a "\r" inside a line, trailing whitespace,
// and messages at and past the attachment limit.
func FuzzCreateJSONPayload(f *testing.F) {
	for _, lineCount := range []int{99, 100, 101} {
		for _, lineBreak := range []string{"\n", "\r\n"} {
			lines := strings.Repeat("line"+lineBreak, lineCount)
			f.Add(lines)
			f.Add(strings.TrimSuffix(lines, lineBreak))
		}
	}

	f.Add(strings.Repeat("line \t\n", MaxAttachments))

	for _, seed := range []string{"", "one\ntwo\n", "\n\n", "\r\n", "one\r\n \r\ntwo", "one\rtwo"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, message string) {
		want := []string{}
		tailStart := 0

		start := 0
		for line := range strings.SplitSeq(message, "\n") {
			lineStart := start
			start += len(line) + 1

			line = strings.TrimSuffix(line, "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}

			if len(want) == MaxAttachments-1 {
				tailStart = lineStart
			}

			want = append(want, line)
		}

		if len(want) > MaxAttachments {
			want = append(want[:MaxAttachments-1], strings.TrimRightFunc(message[tailStart:], unicode.IsSpace))
		}

		assert.Equal(t, want, attachmentTexts(CreateJSONPayload(&Config{}, message).Attachments), "%q", message)
	})
}
