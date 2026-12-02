package gotify

import "strings"

// Token formats.
const (
	// TokenLength is the length of a token from Gotify before 3.0: a prefix
	// letter and 14 characters from [TokenChars]. Gotify 3 still accepts
	// these tokens.
	TokenLength = 15
	// TokenChars lists the characters of a token from Gotify before 3.0.
	TokenChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_"
	// MinEnhancedTokenLength is the minimum length of a token from Gotify 3.0
	// or later. Such a token starts with gtfy, an identifier letter, and a
	// dot, followed by 43 base64url characters that encode a 32-byte key.
	MinEnhancedTokenLength = 49
)

// Token prefixes.
const (
	// applicationTokenPrefix starts an application token from Gotify 3.0 or
	// later.
	applicationTokenPrefix = "gtfya."
	// clientTokenPrefix starts a client token from Gotify 3.0 or later.
	clientTokenPrefix = "gtfyc."
	// legacyApplicationPrefix starts an application token from Gotify before
	// 3.0.
	legacyApplicationPrefix = 'A'
	// legacyClientPrefix starts a client token from Gotify before 3.0.
	legacyClientPrefix = 'C'
)

// legacyTokenBytes marks the bytes of [TokenChars], so a token check reads one
// table entry per byte. A byte of a multibyte character is never marked.
var legacyTokenBytes = byteSet(TokenChars)

// hasTokenForm reports whether token is one kind of Gotify token, in the form
// of Gotify 3.0 and later or of earlier versions.
//
// Parameters:
//   - token: the token.
//   - prefix: the prefix of the kind's Gotify 3 tokens, such as gtfya.
//   - legacyPrefix: the letter that starts the kind's earlier tokens, such as
//     A.
//
// Returns:
//   - bool: true for a token that starts with prefix and has at least
//     [MinEnhancedTokenLength] characters, or a token of [TokenLength]
//     characters from [TokenChars] that starts with legacyPrefix.
func hasTokenForm(token, prefix string, legacyPrefix byte) bool {
	if strings.HasPrefix(token, prefix) {
		return len(token) >= MinEnhancedTokenLength
	}

	if len(token) != TokenLength || token[0] != legacyPrefix {
		return false
	}

	for i := 1; i < len(token); i++ {
		if !legacyTokenBytes[token[i]] {
			return false
		}
	}

	return true
}

// byteSet returns a table that marks each byte of chars.
//
// Parameters:
//   - chars: the bytes to mark.
//
// Returns:
//   - [256]bool: true at the index of each byte of chars.
func byteSet(chars string) [256]bool {
	var set [256]bool

	for i := range len(chars) {
		set[chars[i]] = true
	}

	return set
}
