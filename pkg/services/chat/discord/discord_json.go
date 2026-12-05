package discord

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util"
)

// WebhookPayload is the webhook endpoint payload.
type WebhookPayload struct {
	// ThreadName names the thread the message creates in a forum or media
	// channel, or is empty to send in the channel or the thread_id thread.
	ThreadName string `json:"thread_name,omitempty"`
	// AllowedMentions sets which mentions in the content ping. Without it,
	// Discord pings every mention in a channel webhook's content.
	AllowedMentions *allowedMentions `json:"allowed_mentions,omitzero"`
	// Content is the plain message text, used when the message has no embeds.
	Content string `json:"content,omitempty"`
	// Username replaces the webhook's default username when set.
	Username string `json:"username,omitempty"`
	// AvatarURL replaces the webhook's default avatar when set.
	AvatarURL string `json:"avatar_url,omitempty"`
	// Embeds holds an embed for each message item, at most [MaxEmbeds].
	Embeds []embedItem `json:"embeds,omitempty"`
	// Attachments describes the files sent with the payload, in the order of
	// the multipart file parts.
	Attachments []attachment `json:"attachments,omitempty"`
}

// allowedMentions is Discord's allowed mentions object, which sets which
// mentions in a message's content ping.
type allowedMentions struct {
	// Parse lists the mention types Discord pings from the content. The type
	// everyone covers @everyone and @here. A nil list encodes as an empty
	// one, which pings none of them.
	Parse []string `json:"parse"`
	// Users lists the IDs of users to ping, at most 100.
	Users []string `json:"users,omitempty"`
	// Roles lists the IDs of roles to ping, at most 100.
	Roles []string `json:"roles,omitempty"`
}

// mentionSet holds the mentions that a send pings.
type mentionSet struct {
	// text holds the mentions as Discord writes them, such as
	// "@here <@&123>", or is empty for none.
	text string
	// allowed lets exactly the mentions in text ping.
	allowed allowedMentions
}

// embedBatch holds the items of one Discord message with the embed built from
// each. It also holds each embed's characters that count toward Discord's
// total for a message, so a send builds and counts every embed once.
type embedBatch struct {
	// items holds the message items, whose files the message attaches.
	items []types.MessageItem
	// embeds holds the embed built from each item, without a title.
	embeds []embedItem
	// lengths holds the length of each embed.
	lengths []int
}

// embedParts holds the author and footer of one embed, so a batch makes
// them for all of its embeds in one allocation.
type embedParts struct {
	// author is the embed's author.
	author embedAuthor
	// footer is the embed's footer.
	footer embedFooter
}

// embedItem is one embed in a webhook payload, built from a message item.
type embedItem struct {
	// Footer holds the item's message level as its text, or is nil for an
	// item without a level.
	Footer *embedFooter `json:"footer,omitzero"`
	// Author is set from the embed_author_* fields of the item.
	Author *embedAuthor `json:"author,omitzero"`
	// Image is set from the embed_image_url field of the item.
	Image *embedImage `json:"image,omitzero"`
	// Thumbnail is set from the embed_thumbnail_url field of the item.
	Thumbnail *embedThumbnail `json:"thumbnail,omitzero"`
	// Title is the embed title. Only the first embed of a payload has one.
	Title string `json:"title,omitempty"`
	// Content is the item text, sent as the embed description.
	Content string `json:"description,omitempty"`
	// URL is the embed URL. The service does not set it.
	URL string `json:"url,omitempty"`
	// Timestamp is the item timestamp in RFC 3339 format, in UTC.
	Timestamp string `json:"timestamp,omitempty"`
	// Fields holds the item fields other than the author, image, and
	// thumbnail keys.
	Fields []embedField `json:"fields,omitempty"`
	// Color is the color for the item's message level.
	Color uint `json:"color,omitzero"`
}

// embedFooter is the footer of an embed.
type embedFooter struct {
	// Text is the footer text.
	Text string `json:"text"`
	// IconURL is the URL of the footer icon. The service does not set it.
	IconURL string `json:"icon_url,omitempty"`
}

// embedAuthor is the author of an embed.
type embedAuthor struct {
	// Name is the author name.
	Name string `json:"name,omitempty"`
	// URL is the author URL.
	URL string `json:"url,omitempty"`
	// IconURL is the URL of the author icon.
	IconURL string `json:"icon_url,omitempty"`
}

// embedImage is the image of an embed.
type embedImage struct {
	// URL is the image URL.
	URL string `json:"url,omitempty"`
}

// embedThumbnail is the thumbnail of an embed.
type embedThumbnail struct {
	// URL is the thumbnail URL.
	URL string `json:"url,omitempty"`
}

// embedField is a name and value pair in an embed.
type embedField struct {
	// Name is the field name.
	Name string `json:"name"`
	// Value is the field value.
	Value string `json:"value"`
	// Inline marks the field as inline. The service leaves it false.
	Inline bool `json:"inline,omitzero"`
}

// attachment describes a file sent with a multipart payload.
type attachment struct {
	// Filename is the name of the file.
	Filename string `json:"filename"`
	// ID is the index of the file among the payload's files, from zero.
	ID int `json:"id"`
}

// Payload limits.
const (
	// MaxEmbeds is the most embeds a payload holds. Further items go in
	// further payloads.
	MaxEmbeds = 10
)

// Thread limits from Discord's channel documentation.
const (
	// maxThreadName is the longest thread name, in characters.
	maxThreadName = 100
)

// Mention settings from Discord's allowed mentions documentation.
const (
	// maxMentionIDs is the most user IDs, and the most role IDs, an allowed
	// mentions object lists.
	maxMentionIDs = 100
	// everyoneMentions is the allowed mention type for @everyone and @here.
	everyoneMentions = "everyone"
	// userMentionKind names a user mention in the mentions key, before the
	// colon and the user ID.
	userMentionKind = "user"
	// roleMentionKind names a role mention in the mentions key, before the
	// colon and the role ID.
	roleMentionKind = "role"
)

// Embed limits from Discord's message documentation, in characters.
const (
	// maxEmbedTitle is the longest embed title.
	maxEmbedTitle = 256
	// maxEmbedDescription is the longest embed description.
	maxEmbedDescription = 4096
	// maxEmbedFields is the most fields an embed holds.
	maxEmbedFields = 25
	// maxFieldName is the longest embed field name.
	maxFieldName = 256
	// maxFieldValue is the longest embed field value.
	maxFieldValue = 1024
	// maxFooterText is the longest embed footer text.
	maxFooterText = 2048
	// maxAuthorName is the longest embed author name.
	maxAuthorName = 256
)

// noMentions is the allowed mentions object that lets no mention ping. The
// payloads of requests without mentions share it, since encoding only reads
// it.
var noMentions = allowedMentions{Parse: nil, Users: nil, Roles: nil}

// add lets one mention from the mentions key ping.
//
// Parameters:
//   - mention: everyone, here, user:ID, or role:ID, in any case, without
//     surrounding whitespace.
//
// Returns:
//   - string: the mention as Discord writes it, such as @here or <@&ID>.
//   - error: an error wrapping [ErrInvalidMention] for any other mention.
func (a *allowedMentions) add(mention string) (string, error) {
	kind, mentionID, _ := strings.Cut(mention, ":")

	// A kind matches only at its own byte length. Unicode folding alone reads
	// ſ as s, so uſer would match user.
	switch {
	case strings.EqualFold(mention, "everyone"), strings.EqualFold(mention, "here"):
		if !slices.Contains(a.Parse, everyoneMentions) {
			a.Parse = append(a.Parse, everyoneMentions)
		}

		return "@" + strings.ToLower(mention), nil
	case len(kind) == len(userMentionKind) && strings.EqualFold(kind, userMentionKind) && isSnowflake(mentionID):
		if !slices.Contains(a.Users, mentionID) {
			a.Users = append(a.Users, mentionID)
		}

		return "<@" + mentionID + ">", nil
	case len(kind) == len(roleMentionKind) && strings.EqualFold(kind, roleMentionKind) && isSnowflake(mentionID):
		if !slices.Contains(a.Roles, mentionID) {
			a.Roles = append(a.Roles, mentionID)
		}

		return "<@&" + mentionID + ">", nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidMention, mention)
	}
}

// apply puts the mentions on one request's payload.
//
// The request lets only these mentions ping, so a mention in the message
// text, such as @everyone in a log line, never does. The mentions go in front
// of the content, or are the whole content when the message goes as embeds.
// An empty set lets no mention ping.
//
// Parameters:
//   - payload: the request's payload.
func (m *mentionSet) apply(payload *WebhookPayload) {
	if m.text == "" {
		payload.AllowedMentions = &noMentions

		return
	}

	allowed := m.allowed
	payload.AllowedMentions = &allowed

	if payload.Content == "" {
		payload.Content = m.text
	} else {
		payload.Content = m.text + " " + payload.Content
	}
}

// fits reports whether content still fits Discord's 2000-character limit
// for message content with the mentions in front of it.
//
// Parameters:
//   - content: the message content.
//
// Returns:
//   - bool: whether the mentions and content fit together.
func (m *mentionSet) fits(content string) bool {
	if m.text == "" {
		return true
	}

	return utf8.RuneCountInString(m.text)+1+utf8.RuneCountInString(content) <= ChunkSize
}

// hasEmbedFields checks if the fields contain any fields that should trigger embed processing.
//
// Parameters:
//   - fields: the item fields.
//
// Returns:
//   - bool: whether there are any fields.
func hasEmbedFields(fields []types.Field) bool {
	return len(fields) > 0
}

// processEmbedFields processes MessageItem fields into embed components.
// These keys set the embed's author, image, and thumbnail:
//   - embed_author_name, embed_author_url, embed_author_icon_url: the author.
//   - embed_image_url: the image.
//   - embed_thumbnail_url: the thumbnail.
//
// Every other field becomes an embed field.
//
// Parameters:
//   - fields: the item fields.
//   - embedFields: empty storage for the embed fields, with room for them all.
//   - slot: the author to fill when the fields set one.
//
// Returns:
//   - *embedAuthor: the author, or nil without author fields.
//   - *embedImage: the image, or nil without an image field.
//   - *embedThumbnail: the thumbnail, or nil without a thumbnail field.
//   - []embedField: the other fields, in order.
func processEmbedFields(
	fields []types.Field,
	embedFields []embedField,
	slot *embedAuthor,
) (*embedAuthor, *embedImage, *embedThumbnail, []embedField) {
	var (
		author    *embedAuthor
		image     *embedImage
		thumbnail *embedThumbnail
	)

	for _, field := range fields {
		switch field.Key {
		case "embed_author_name":
			if author == nil {
				author = slot
			}

			author.Name = field.Value
		case "embed_author_url":
			if author == nil {
				author = slot
			}

			author.URL = field.Value
		case "embed_author_icon_url":
			if author == nil {
				author = slot
			}

			author.IconURL = field.Value
		case "embed_image_url":
			image = &embedImage{URL: field.Value}
		case "embed_thumbnail_url":
			thumbnail = &embedThumbnail{URL: field.Value}
		default:
			// Regular fields become embed fields
			//nolint:exhaustruct_v5 // Inline is optional and defaults to false
			embedFields = append(embedFields, embedField{
				Name:  field.Key,
				Value: field.Value,
			})
		}
	}

	return author, image, thumbnail, embedFields
}

// CreatePayloadFromItems creates a JSON payload to be sent to the discord webhook API.
//
// A single plain item becomes the message content, and any other items become
// embeds, at most [MaxEmbeds] of them. Items past that limit are left out, so
// callers send them in further payloads. Discord treats content of only
// whitespace as empty, so such an item is rejected before a request.
//
// Parameters:
//   - items: the message items.
//   - title: the title of the first embed.
//   - colors: the embed color for each message level.
//
// Returns:
//   - WebhookPayload: the payload.
//   - error: [ErrEmptyMessage] for no items or a single plain item whose text
//     is empty or only whitespace.
func CreatePayloadFromItems(
	items []types.MessageItem,
	title string,
	colors [types.MessageLevelCount]uint,
) (WebhookPayload, error) {
	if len(items) < 1 {
		return WebhookPayload{}, ErrEmptyMessage
	}

	if sendsAsContent(items, title) {
		return contentPayload(&items[0])
	}

	items = items[:min(MaxEmbeds, len(items))]
	all := newEmbedBatch(items, colors)

	return createEmbedPayload(all.cut(0, len(items), util.Ellipsis(title, maxEmbedTitle))), nil
}

// contentPayload creates the payload that sends the item's text as the
// message content.
//
// Parameters:
//   - item: the message item.
//
// Returns:
//   - WebhookPayload: the payload.
//   - error: [ErrEmptyMessage] for text that is empty or only whitespace,
//     which Discord treats as empty.
func contentPayload(item *types.MessageItem) (WebhookPayload, error) {
	if strings.TrimSpace(item.Text) == "" {
		return WebhookPayload{}, ErrEmptyMessage
	}

	return WebhookPayload{
		Content: item.Text,
	}, nil
}

// sendsAsContent reports whether items go out as plain message content rather
// than embeds. That holds for a single item of at most [ChunkSize] runes,
// without a title, a level, a timestamp, embed fields, or a file.
//
// Parameters:
//   - items: the message items.
//   - title: the title of the first embed.
//
// Returns:
//   - bool: whether the items are sent as the message content.
func sendsAsContent(items []types.MessageItem, title string) bool {
	if len(items) != 1 || title != "" {
		return false
	}

	item := items[0]

	return item.Level == types.Unknown &&
		item.Timestamp.IsZero() &&
		!hasEmbedFields(item.Fields) &&
		item.File == nil &&
		utf8.RuneCountInString(item.Text) <= ChunkSize
}

// createEmbedPayload creates a webhook payload from the batch's embeds and an
// attachment entry for each of their files. The embeds stay within
// [TotalChunkSize] characters together, as [fitEmbed] shortens an embed that
// does not fit in the characters left. It shortens the embeds in place and
// updates their lengths to match.
//
// Parameters:
//   - batch: the items and their embeds, at least one and at most [MaxEmbeds].
//
// Returns:
//   - WebhookPayload: the payload.
func createEmbedPayload(batch embedBatch) WebhookPayload {
	var attachments []attachment

	for _, item := range batch.items {
		if item.File != nil {
			attachments = append(attachments, attachment{
				ID:       len(attachments),
				Filename: item.File.Name,
			})
		}
	}

	remaining := TotalChunkSize
	for i := range batch.embeds {
		batch.lengths[i] = fitEmbed(&batch.embeds[i], batch.lengths[i], remaining)
		remaining = max(remaining-batch.lengths[i], 0)
	}

	return WebhookPayload{
		Embeds:      batch.embeds,
		Attachments: attachments,
	}
}

// newEmbedBatch builds the embed for each item and counts its length. The
// embeds' fields come from one allocation, and so do their authors and
// footers when any item has a level or fields.
//
// Parameters:
//   - items: the message items.
//   - colors: the embed color for each message level.
//
// Returns:
//   - embedBatch: the items with their embeds and lengths.
func newEmbedBatch(items []types.MessageItem, colors [types.MessageLevelCount]uint) embedBatch {
	batch := embedBatch{
		items:   items,
		embeds:  make([]embedItem, len(items)),
		lengths: make([]int, len(items)),
	}

	fieldCount, needsParts := 0, false
	for i := range items {
		fieldCount += len(items[i].Fields)
		needsParts = needsParts || items[i].Level != types.Unknown || len(items[i].Fields) > 0
	}

	var (
		fields []embedField
		parts  []embedParts
	)

	if fieldCount > 0 {
		fields = make([]embedField, fieldCount)
	}

	if needsParts {
		parts = make([]embedParts, len(items))
	}

	for i := range items {
		count := len(items[i].Fields)

		var itemParts *embedParts
		if parts != nil {
			itemParts = &parts[i]
		}

		batch.embeds[i] = newEmbed(&items[i], colors, fields[:0:count], itemParts)
		batch.lengths[i] = embedLength(&batch.embeds[i])
		fields = fields[count:]
	}

	return batch
}

// cut returns a range of the items as the batch of one message. It sets the
// title on the range's first embed and adds the title to that embed's length,
// changing the source batch too, so each range is cut once. Each slice's
// capacity ends with the range, so appending to one batch cannot change the
// next.
//
// Parameters:
//   - start: the index of the first item.
//   - end: the index after the last item, past start.
//   - title: the title, within Discord's title limit.
//
// Returns:
//   - embedBatch: the items, embeds, and lengths from start up to end.
func (b *embedBatch) cut(start, end int, title string) embedBatch {
	b.embeds[start].Title = title
	b.lengths[start] += utf8.RuneCountInString(title)

	return embedBatch{
		items:   b.items[start:end:end],
		embeds:  b.embeds[start:end:end],
		lengths: b.lengths[start:end:end],
	}
}

// newEmbed creates the embed for item, with its text, fields, and footer
// shortened to Discord's limits and fields past the 25th left out.
//
// Parameters:
//   - item: the message item.
//   - colors: the embed color for each message level.
//   - fields: empty storage for the embed's fields, with room for the item's
//     fields.
//   - parts: the author and footer to fill, which may be nil only for an item
//     without a level or fields.
//
// Returns:
//   - embedItem: the embed, without a title.
func newEmbed(
	item *types.MessageItem,
	colors [types.MessageLevelCount]uint,
	fields []embedField,
	parts *embedParts,
) embedItem {
	color := uint(0)
	if item.Level >= types.Unknown && int(item.Level) < len(colors) {
		color = colors[item.Level]
	}

	var author *embedAuthor
	if parts != nil {
		author = &parts.author
	}

	author, image, thumbnail, embedFields := processEmbedFields(item.Fields, fields, author)

	if author != nil {
		author.Name = util.Ellipsis(author.Name, maxAuthorName)
	}

	embedFields = embedFields[:min(len(embedFields), maxEmbedFields)]
	for i := range embedFields {
		embedFields[i].Name = util.Ellipsis(embedFields[i].Name, maxFieldName)
		embedFields[i].Value = util.Ellipsis(embedFields[i].Value, maxFieldValue)
	}

	//nolint:exhaustruct_v5 // Fields are conditionally set below
	embed := embedItem{
		Content:   util.Ellipsis(item.Text, maxEmbedDescription),
		Color:     color,
		Author:    author,
		Image:     image,
		Thumbnail: thumbnail,
		Fields:    embedFields,
	}

	if item.Level != types.Unknown {
		parts.footer.Text = util.Ellipsis(item.Level.String(), maxFooterText)
		embed.Footer = &parts.footer
	}

	if !item.Timestamp.IsZero() {
		embed.Timestamp = item.Timestamp.UTC().Format(time.RFC3339)
	}

	return embed
}

// embedLength returns the characters of an embed that count toward Discord's
// total for a message: its title, description, field names and values, footer
// text, and author name.
//
// Parameters:
//   - embed: the embed.
//
// Returns:
//   - int: the character count.
func embedLength(embed *embedItem) int {
	length := utf8.RuneCountInString(embed.Title) + utf8.RuneCountInString(embed.Content)

	for i := range embed.Fields {
		length += fieldLength(&embed.Fields[i])
	}

	if embed.Footer != nil {
		length += utf8.RuneCountInString(embed.Footer.Text)
	}

	if embed.Author != nil {
		length += utf8.RuneCountInString(embed.Author.Name)
	}

	return length
}

// fieldLength returns the characters of an embed field that count toward
// Discord's total for a message, its name and its value.
//
// Parameters:
//   - field: the embed field.
//
// Returns:
//   - int: the character count.
func fieldLength(field *embedField) int {
	return utf8.RuneCountInString(field.Name) + utf8.RuneCountInString(field.Value)
}

// fitEmbed shortens an embed to at most budget characters, as [embedLength]
// counts them, by dropping fields from the end, then shortening the
// description, the author name, and the footer text in turn. An author or
// footer left without text is removed, since Discord requires their text. A
// negative budget counts as zero.
//
// Parameters:
//   - embed: the embed to shorten.
//   - length: the embed's characters that count toward Discord's total.
//   - budget: the most characters the embed may have.
//
// Returns:
//   - int: the embed's length once it is shortened.
func fitEmbed(embed *embedItem, length, budget int) int {
	budget = max(budget, 0)

	if length <= budget {
		return length
	}

	for len(embed.Fields) > 0 && length > budget {
		length -= fieldLength(&embed.Fields[len(embed.Fields)-1])
		embed.Fields = embed.Fields[:len(embed.Fields)-1]
	}

	// shorten returns text without the characters the embed is over budget.
	// Text that Ellipsis cuts holds exactly the runes it keeps.
	shorten := func(text string) string {
		count := utf8.RuneCountInString(text)
		keep := count - (length - budget)
		length -= count - max(keep, 0)

		return util.Ellipsis(text, keep)
	}

	if length > budget {
		embed.Content = shorten(embed.Content)
	}

	if embed.Author != nil && length > budget {
		if embed.Author.Name = shorten(embed.Author.Name); embed.Author.Name == "" {
			embed.Author = nil
		}
	}

	if embed.Footer != nil && length > budget {
		if embed.Footer.Text = shorten(embed.Footer.Text); embed.Footer.Text == "" {
			embed.Footer = nil
		}
	}

	return length
}
