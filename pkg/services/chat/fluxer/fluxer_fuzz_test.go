package fluxer

import (
	"encoding/json/v2"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
)

// FuzzConfigPostURL checks the URL that a config posts to, for any config that
// passes the checks.
//
// The URL parses, keeps the config's host, and ends with an API version,
// /webhooks, the webhook ID, and the token. No segment of its path is "." or
// "..". The config's service URL reads back as a config that posts to the same
// URL.
//
// The seed corpus holds a webhook of the instance Fluxer runs, a base path
// with an API version, one without a base path, a host with a port and
// without TLS, a thread, a token and a base path that need an escape, a base
// path that walks up, an IPv6 host with a zone, and values that are not valid
// UTF-8.
func FuzzConfigPostURL(f *testing.F) {
	f.Add("fluxer.com", "api", testWebhookID, testToken, "", false)
	f.Add("fluxer.com", "/api/v1/", testWebhookID, testToken, "", false)
	f.Add("api.example.com", "", testWebhookID, testToken, "", false)
	f.Add("chat.example.com:8080", "api", testWebhookID, testToken, "", true)
	f.Add("fluxer.com", "api", testWebhookID, testToken, testThreadID, false)
	f.Add("fluxer.com", "my api/v2", "0", "a?b#c%d e", "", false)
	f.Add("fluxer.com", "api/../admin", testWebhookID, "..", "1&wait=true", false)
	f.Add("[fe80::1%eth0]:8443", "a//b", testWebhookID, "*", "", false)
	f.Add("fluxer.com", "\xff", testWebhookID, "\xfe", "", false)

	f.Fuzz(func(t *testing.T, host, basePath, webhookID, token, threadID string, disableTLS bool) {
		config := Config{
			Host: host, BasePath: basePath, WebhookID: webhookID, Token: token, ThreadID: threadID, DisableTLS: disableTLS,
		}

		target, err := config.postURL()
		if err != nil {
			return
		}

		parsed, err := url.Parse(target)
		require.NoError(t, err)

		wantScheme := schemeHTTPS
		if disableTLS {
			wantScheme = schemeHTTP
		}

		assert.Equal(t, wantScheme, parsed.Scheme)
		assert.Equal(t, host, parsed.Host)

		segments := serviceurl.SplitEscapedPath(parsed.EscapedPath())
		count := len(segments)
		require.GreaterOrEqual(t, count, webhookSegments+2)

		assert.Equal(t, []string{webhooksSegment, webhookID, token}, segments[count-webhookSegments:])
		assert.True(t, isVersion(segments[count-webhookSegments-1]), "segment before /webhooks in %q", target)
		assert.NotContains(t, strings.Split(parsed.EscapedPath(), "/"), ".")
		assert.NotContains(t, strings.Split(parsed.EscapedPath(), "/"), "..")

		wantQuery := ""
		if threadID != "" {
			wantQuery = threadQuery + threadID
		}

		assert.Equal(t, wantQuery, parsed.RawQuery)
		assert.Empty(t, parsed.Fragment)

		written, err := url.Parse(config.GetURL().String())
		require.NoError(t, err)

		readBack := &Config{}
		require.NoError(t, readBack.SetURL(written))

		again, err := readBack.postURL()
		require.NoError(t, err)
		assert.Equal(t, target, again)
	})
}

// FuzzMessageParts checks that every part of a split text fits in one Fluxer
// message, which holds 4000 UTF-16 code units.
//
// The seed corpus holds a short text, texts at and past the limit, characters
// of two units at and past the limit, long texts with one and with many such
// characters, a long text of words, and long texts with bytes that are not
// valid UTF-8.
func FuzzMessageParts(f *testing.F) {
	f.Add("backup ok")
	f.Add(strings.Repeat("a", maxContentUnits))
	f.Add(strings.Repeat("a", maxContentUnits+1))
	f.Add(strings.Repeat("😀", maxContentUnits/2))
	f.Add(strings.Repeat("😀", maxContentUnits/2+1))
	f.Add(strings.Repeat("a", maxContentUnits) + "😀")
	f.Add(strings.Repeat("word 😀 ", 900))
	f.Add(strings.Repeat("😀", 1500) + strings.Repeat("a", 3000))
	f.Add(strings.Repeat("word ", 2000))
	f.Add(strings.Repeat("a", maxContentUnits) + "\xff")
	f.Add(strings.Repeat("\xf0a", 3000))

	f.Fuzz(func(t *testing.T, text string) {
		for _, part := range msgtext.Partition(text, partSize(text), maxSearchCharacters) {
			require.LessOrEqual(t, unitsOf(part.Text), maxContentUnits)
		}
	})
}

// FuzzWebhookPayloadEncode checks that a payload encodes to the bytes
// json.Marshal writes for it.
//
// The seed corpus holds:
//   - a message alone, and one with a name and an avatar
//   - an empty message
//   - quotes, a backslash, line breaks, and a control character
//   - markup, which JSON does not escape
//   - text outside ASCII, the line separator U+2028, and an invalid byte
//   - text long enough to outgrow the room kept for escaped characters
func FuzzWebhookPayloadEncode(f *testing.F) {
	f.Add("backup ok", "", "")
	f.Add("backup ok", "Backup Bot", "https://img.example.com/a.png")
	f.Add("", "", "")
	f.Add("a\n\"b\"\\\r\t\x00\x1f", "\"Bot\"", "")
	f.Add("<b>done</b> & <br>", "", "https://img.example.com/a.png?x=1&y=<2>")
	f.Add("é\u2028\xff 😀", "é\xff", "\xff")
	f.Add(strings.Repeat("\"", 64), strings.Repeat("\n", 64), "")

	f.Fuzz(func(t *testing.T, content, username, avatarURL string) {
		payload := webhookPayload{Content: content, Username: username, AvatarURL: avatarURL}

		want, err := json.Marshal(&payload, jsonopts.Default)
		require.NoError(t, err)

		require.Equal(t, string(want), string(payload.encode()))
	})
}

// FuzzErrorBodyReason checks what an error quotes from any reply body. The
// reason holds only the characters of codes and field paths and the
// punctuation the service adds. It is bounded however long the reply is.
//
// The seed corpus holds Fluxer's error replies, a reply with markup and line
// breaks in every field, errors of another shape, and text that is not JSON.
func FuzzErrorBodyReason(f *testing.F) {
	f.Add(`{"code":"UNKNOWN_WEBHOOK","message":"Unknown webhook."}`)
	f.Add(`{"code":"INVALID_FORM_BODY","errors":[{"path":"content","code":"CONTENT_EXCEEDS_MAX_LENGTH"}]}`)
	f.Add(`{"code":"<b>\n","errors":[{"path":"a\nb","code":"<i>"},{"path":"ok","code":"line\nbreak"}]}`)
	f.Add(`{"code":"RATE_LIMITED","errors":{"content":{"_errors":[]}}}`)
	f.Add(`<html>Bad Gateway</html>`)

	// maxReason is the longest reason: a code, and five paths with their codes
	// and separators, inside parentheses.
	const maxReason = maxNameLength + 2 + maxFieldErrors*(2*maxNameLength+4)

	f.Fuzz(func(t *testing.T, body string) {
		var parsed errorBody
		if json.Unmarshal([]byte(body), &parsed, jsonopts.Default) != nil {
			return
		}

		reason := parsed.reason()

		assert.LessOrEqual(t, len(reason), maxReason)

		for _, char := range reason {
			if !isName(string(char)) && !strings.ContainsRune(" :,()", char) {
				t.Fatalf("reason %q quotes %q", reason, char)
			}
		}
	})
}
