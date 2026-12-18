package matrix

import "github.com/nicholas-fedor/shoutrrr/pkg/format"

// messageFormat is the format a message is written in.
type messageFormat int

// Message formats, in the order of their names in the enum formatter.
const (
	// FormatText sends the message as plain text.
	FormatText messageFormat = iota
	// FormatHTML sends the message as HTML, with its plain text beside it.
	FormatHTML
	// FormatMarkdown sends the message rendered from Markdown to HTML, with its
	// plain text beside it.
	FormatMarkdown
)

// formats names the message formats, as the format key takes them.
var formats = format.CreateEnumFormatter([]string{"Text", "HTML", "Markdown"})
