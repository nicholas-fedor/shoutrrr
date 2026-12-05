package discord

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util"
)

// FuzzCreateEmbedPayload checks that a payload built from embeds counted once
// matches one built by counting each embed again after every step of
// shortening it, as the embeds of a message are fitted into Discord's total.
//
// Each input builds count items whose text is text repeated, each with fields
// embed fields of its index and text repeated fieldRepeat times, and an
// author, at level.
//
// The seed corpus covers:
//   - Items that fit without shortening.
//   - An item whose fields are dropped.
//   - Items whose descriptions are shortened.
//   - Authors and footers left without text.
//   - Multi-byte text and invalid bytes.
//   - A title long enough to be shortened.
func FuzzCreateEmbedPayload(f *testing.F) {
	for _, seed := range []struct {
		text, author, title  string
		repeat, fieldRepeat  uint16
		count, fields, level uint8
	}{
		{text: "hello ", author: "bot", title: "Updates", repeat: 3, fieldRepeat: 2, count: 3, fields: 2, level: 2},
		{text: "x", author: "bot", repeat: 100, fieldRepeat: 900, count: 1, fields: 25, level: 1},
		{text: "lorem ipsum ", author: "author", title: "t", repeat: 400, fieldRepeat: 10, count: 4, fields: 3, level: 3},
		{text: "x", author: "a", repeat: 2000, fieldRepeat: 0, count: 2, fields: 0, level: 4},
		{text: "世界 ", author: "작성자", title: "こんにちは", repeat: 1500, fieldRepeat: 40, count: 3, fields: 5, level: 2},
		{text: "bad \xff ", author: "\xfe", repeat: 900, fieldRepeat: 3, count: 2, fields: 1, level: 1},
		{text: "t", title: strings.Repeat("T", 300), repeat: 5000, count: 1, level: 0},
	} {
		f.Add(seed.text, seed.repeat, seed.fieldRepeat, seed.count, seed.fields, seed.author, seed.title, seed.level)
	}

	colors := (&Config{}).LevelColors()

	f.Fuzz(func(t *testing.T, text string, repeat, fieldRepeat uint16, count, fields uint8,
		author, title string, level uint8,
	) {
		if len(text)*int(repeat) > 1<<16 || len(text)*int(fieldRepeat) > 1<<14 {
			t.Skip()
		}

		items := make([]types.MessageItem, int(count)%MaxEmbeds+1)
		for i := range items {
			itemFields := make([]types.Field, 0, int(fields)%30+1)
			for j := range int(fields) % 30 {
				itemFields = append(itemFields, types.Field{Key: "field " + strconv.Itoa(j), Value: strconv.Itoa(i) + strings.Repeat(text, int(fieldRepeat))})
			}

			itemFields = append(itemFields, types.Field{Key: "embed_author_name", Value: author})

			items[i] = types.MessageItem{
				Text:   strings.Repeat(text, int(repeat)),
				Level:  types.MessageLevel(int(level) % types.MessageLevelCount),
				Fields: itemFields,
			}
		}

		embedTitle := util.Ellipsis(title, maxEmbedTitle)
		want := createEmbedPayloadCounting(items, embedTitle, colors)

		all := newEmbedBatch(items, colors)
		got := createEmbedPayload(all.cut(0, len(items), embedTitle))
		require.Equal(t, want, got)
	})
}

// createEmbedPayloadCounting builds the payload for items as
// createEmbedPayload does, counting each embed again after every step of
// shortening it. FuzzCreateEmbedPayload compares createEmbedPayload with it.
//
// Parameters:
//   - items: the message items, at least one and at most [MaxEmbeds].
//   - title: the title of the first embed, within Discord's title limit.
//   - colors: the embed color for each message level.
//
// Returns:
//   - WebhookPayload: the payload.
func createEmbedPayloadCounting(items []types.MessageItem, title string, colors [types.MessageLevelCount]uint) WebhookPayload {
	embeds := make([]embedItem, 0, len(items))

	for i := range items {
		item := &items[i]
		embeds = append(embeds, newEmbed(item, colors, make([]embedField, 0, len(item.Fields)), &embedParts{}))
	}

	embeds[0].Title = title

	remaining := TotalChunkSize

	for i := range embeds {
		embed := &embeds[i]
		budget := max(remaining, 0)

		for len(embed.Fields) > 0 && embedLength(embed) > budget {
			embed.Fields = embed.Fields[:len(embed.Fields)-1]
		}

		shorten := func(text string) string {
			return util.Ellipsis(text, utf8.RuneCountInString(text)-(embedLength(embed)-budget))
		}

		if embedLength(embed) > budget {
			embed.Content = shorten(embed.Content)
		}

		if embed.Author != nil && embedLength(embed) > budget {
			if embed.Author.Name = shorten(embed.Author.Name); embed.Author.Name == "" {
				embed.Author = nil
			}
		}

		if embed.Footer != nil && embedLength(embed) > budget {
			if embed.Footer.Text = shorten(embed.Footer.Text); embed.Footer.Text == "" {
				embed.Footer = nil
			}
		}

		remaining = max(remaining-embedLength(embed), 0)
	}

	return WebhookPayload{Embeds: embeds, Attachments: nil}
}
