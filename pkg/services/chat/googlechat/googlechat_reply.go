package googlechat

import "github.com/nicholas-fedor/shoutrrr/pkg/format"

// replyOption is what Google Chat does with a message whose thread key names
// no thread yet.
type replyOption int

// Reply options, in the order of their names in the enum formatter.
const (
	// ReplyOrNewThread starts a new thread for a thread key that names none.
	ReplyOrNewThread replyOption = iota
	// ReplyOrFail refuses a message that cannot join the thread.
	ReplyOrFail
)

// replyOptions names the reply options as the Google Chat API does.
var replyOptions = format.CreateEnumFormatter([]string{
	"REPLY_MESSAGE_FALLBACK_TO_NEW_THREAD",
	"REPLY_MESSAGE_OR_FAIL",
})

// String returns the option's name in the Google Chat API.
//
// Returns:
//   - string: the name, such as REPLY_MESSAGE_OR_FAIL.
func (o replyOption) String() string {
	return replyOptions.Print(int(o))
}
