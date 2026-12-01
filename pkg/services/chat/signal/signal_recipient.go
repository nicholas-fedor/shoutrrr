package signal

import (
	"fmt"
	"slices"
	"strings"
)

// recipientKind is the kind of a Signal recipient, which decides its batch.
type recipientKind int

// batchCounts holds the number of a send's recipients of each kind, indexed by
// the kind.
type batchCounts [usernameRecipient + 1]int

// Recipient kinds.
const (
	// invalidRecipient is a recipient of no kind the REST API accepts.
	invalidRecipient recipientKind = iota
	// phoneRecipient is a phone number.
	phoneRecipient
	// groupRecipient is a group ID.
	groupRecipient
	// usernameRecipient is a username.
	usernameRecipient
)

// Recipient formats.
const (
	// usernamePrefix marks a Signal username recipient.
	usernamePrefix = "u:"
	// groupPrefix marks a Signal group recipient, as signal-cli-rest-api
	// writes it before the base64 group ID.
	groupPrefix = "group."
)

// groupIDBytes marks the bytes a group ID may hold after its prefix. These are
// ASCII letters and digits, the "+", "/", "-", and "_" of the standard and the
// URL-safe base64 alphabets, and the "=" of base64 padding.
var groupIDBytes = func() [256]bool {
	var table [256]bool

	for c := range table {
		table[c] = 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			strings.IndexByte("+/=-_", byte(c)) >= 0
	}

	return table
}()

// parseRecipients parses recipient phone numbers, group IDs, and usernames from URL path segments.
// It handles group IDs that may contain "/" characters by accumulating consecutive segments.
//
// Parameters:
//   - pathParts: the URL path segments to parse
//
// Returns:
//   - []string: the parsed recipients
//   - error: if parsing fails, nil otherwise
func parseRecipients(pathParts []string) ([]string, error) {
	if len(pathParts) == 0 {
		return nil, ErrNoRecipients
	}

	var (
		recipients     []string
		currentGroupID strings.Builder
	)

	inGroupID := false

	for _, part := range pathParts {
		switch {
		case strings.HasPrefix(part, groupPrefix):
			if inGroupID {
				recipients = append(recipients, currentGroupID.String())
			}

			currentGroupID.Reset()
			currentGroupID.WriteString(part)

			inGroupID = true

		case inGroupID && !strings.HasPrefix(part, "+") && !isValidUsername(part):
			currentGroupID.WriteString("/")
			currentGroupID.WriteString(part)

		default:
			if inGroupID {
				recipients = append(recipients, currentGroupID.String())
				inGroupID = false
			}

			recipients = append(recipients, part)
		}
	}

	if inGroupID {
		recipients = append(recipients, currentGroupID.String())
	}

	if err := validateRecipients(recipients); err != nil {
		return nil, err
	}

	return recipients, nil
}

// validateRecipients checks that every recipient is a phone number, group ID,
// or username.
//
// Parameters:
//   - recipients: the recipients to check.
//
// Returns:
//   - error: [ErrInvalidRecipient] naming the first invalid recipient, or nil.
func validateRecipients(recipients []string) error {
	for _, recipient := range recipients {
		if kindOf(recipient) == invalidRecipient {
			return fmt.Errorf("%w: %s", ErrInvalidRecipient, recipient)
		}
	}

	return nil
}

// batchRecipients checks recipients and splits them so each /v2/send payload
// holds one kind, because the REST API rejects a request that mixes them.
//
// The phone numbers share the first batch and the usernames the next, each in
// the order given. Each group ID then gets its own batch. The batches share
// memory with recipients and with each other, so a caller must not change
// them.
//
// Parameters:
//   - recipients: the recipients of a send.
//
// Returns:
//   - [][]string: the batches, or nil for no recipients.
//   - error: [ErrInvalidRecipient] naming the first invalid recipient, or nil.
func batchRecipients(recipients []string) ([][]string, error) {
	counts := countRecipients(recipients)
	if counts[invalidRecipient] > 0 {
		return nil, validateRecipients(recipients)
	}

	phones, usernames := counts[phoneRecipient], counts[usernameRecipient]
	count := counts.batches()

	switch {
	case count == 0:
		return nil, nil
	case phones == len(recipients), usernames == len(recipients):
		// Recipients of one kind other than groups are the one batch.
		return [][]string{slices.Clip(recipients)}, nil
	default:
	}

	batches := make([][]string, 0, count)

	// The phone numbers and the usernames fill one shared slice, phone numbers
	// first, so their two batches cost one allocation.
	shared := make([]string, phones+usernames)
	if phones > 0 {
		batches = append(batches, shared[:phones:phones])
	}

	if usernames > 0 {
		batches = append(batches, shared[phones:])
	}

	phone, username := 0, phones

	// Every recipient is valid here, so its prefix alone gives its kind.
	for i, recipient := range recipients {
		switch {
		case strings.HasPrefix(recipient, groupPrefix):
			batches = append(batches, recipients[i:i+1:i+1])
		case strings.HasPrefix(recipient, usernamePrefix):
			shared[username] = recipient
			username++
		default:
			shared[phone] = recipient
			phone++
		}
	}

	return batches, nil
}

// countRecipients counts recipients by kind.
//
// Parameters:
//   - recipients: the recipients of a send.
//
// Returns:
//   - batchCounts: the number of recipients of each kind.
func countRecipients(recipients []string) batchCounts {
	var counts batchCounts

	for _, recipient := range recipients {
		counts[kindOf(recipient)]++
	}

	return counts
}

// batches returns the number of batches the counted recipients go into.
// Invalid recipients go into none.
//
// Returns:
//   - int: one batch for any phone numbers, one for any usernames, and one
//     for each group ID.
func (c batchCounts) batches() int {
	return min(c[phoneRecipient], 1) + min(c[usernameRecipient], 1) + c[groupRecipient]
}

// kindOf returns the kind of a recipient.
//
// Parameters:
//   - recipient: the recipient.
//
// Returns:
//   - recipientKind: the recipient's kind, or the invalid kind when it is none
//     of the three.
func kindOf(recipient string) recipientKind {
	switch {
	case isValidPhoneNumber(recipient):
		return phoneRecipient
	case isValidGroupID(recipient):
		return groupRecipient
	case isValidUsername(recipient):
		return usernameRecipient
	default:
		return invalidRecipient
	}
}

// isValidPhoneNumber checks if the string is a valid phone number. A phone
// number holds at least one character. Each is an ASCII digit, a sign, a
// parenthesis, or ASCII whitespace other than the vertical tab.
//
// Parameters:
//   - phone: the phone number string to validate
//
// Returns:
//   - bool: true if valid, false otherwise
func isValidPhoneNumber(phone string) bool {
	if phone == "" {
		return false
	}

	for i := range len(phone) {
		switch c := phone[i]; {
		case '0' <= c && c <= '9':
		case c == '+', c == '-', c == '(', c == ')', c == ' ', c == '\t', c == '\n', c == '\f', c == '\r':
		default:
			return false
		}
	}

	return true
}

// isValidGroupID reports whether the string is a valid group ID. A group ID is
// "group." followed by at least one base64 character.
//
// Parameters:
//   - groupID: the group ID string to validate
//
// Returns:
//   - bool: true if valid, false otherwise
func isValidGroupID(groupID string) bool {
	encoded, found := strings.CutPrefix(groupID, groupPrefix)
	if !found || encoded == "" {
		return false
	}

	for i := range len(encoded) {
		if !groupIDBytes[encoded[i]] {
			return false
		}
	}

	return true
}

// isValidUsername checks if the string is a Signal username recipient.
//
// Parameters:
//   - username: the username string to validate
//
// Returns:
//   - bool: true if it has a u: prefix and a non-empty remainder
func isValidUsername(username string) bool {
	rest, ok := strings.CutPrefix(username, usernamePrefix)

	return ok && rest != ""
}
