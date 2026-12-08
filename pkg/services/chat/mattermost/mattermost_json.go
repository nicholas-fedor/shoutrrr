package mattermost

import (
	"encoding/json/v2"
	"fmt"

	"github.com/nicholas-fedor/shoutrrr/internal/chaticon"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// JSON represents the payload structure for Mattermost notifications.
type JSON struct {
	// Text is the message, with the title on its own line before it.
	Text string `json:"text"`
	// UserName overrides the webhook's user name, left out when empty.
	UserName string `json:"username,omitempty"`
	// Channel overrides the webhook's channel, left out when empty.
	Channel string `json:"channel,omitempty"`
	// IconEmoji overrides the webhook's icon with an emoji, left out when
	// empty.
	IconEmoji string `json:"icon_emoji,omitempty"`
	// IconURL overrides the webhook's icon with an image URL, left out when
	// empty.
	IconURL string `json:"icon_url,omitempty"`
}

// SetIcon sets the icon URL or the icon emoji and clears the other.
//
// Parameters:
//   - icon: a URL for [JSON.IconURL], an emoji name for
//     [JSON.IconEmoji], or empty to clear both.
func (j *JSON) SetIcon(icon string) {
	if chaticon.IsURL(icon) {
		j.IconURL, j.IconEmoji = icon, ""

		return
	}

	j.IconURL, j.IconEmoji = "", icon
}

// CreateJSONPayload generates a JSON payload for the Mattermost service.
//
// Parameters:
//   - config: the configuration with the message options.
//   - message: the message to send.
//   - params: optional username and channel overrides. The send applies
//     every other param to config first.
//
// Returns:
//   - []byte: the JSON payload.
//   - error: [ErrMessageMissing] when the title and message are both empty, or
//     the encoding error.
func CreateJSONPayload(config *Config, message string, params *types.Params) ([]byte, error) {
	text := msgtext.Titled(config.Title, message)
	if text == "" {
		return nil, ErrMessageMissing
	}

	payload := JSON{
		Text:      text,
		UserName:  config.UserName,
		Channel:   config.Channel,
		IconEmoji: "",
		IconURL:   "",
	}

	if params != nil {
		if value, found := (*params)[userNameParam]; found {
			payload.UserName = value
		}

		if value, found := (*params)[channelParam]; found {
			payload.Channel = value
		}
	}

	payload.SetIcon(config.Icon)

	payloadBytes, err := json.Marshal(&payload, jsonopts.Default)
	if err != nil {
		return nil, fmt.Errorf("marshaling Mattermost payload to JSON: %w", err)
	}

	return payloadBytes, nil
}
