package signal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseRecipients verifies that path segments become phone numbers,
// usernames, and group IDs, joining the segments a slash in a group ID
// splits until the next phone number with a + prefix, username, or group.
func TestParseRecipients(t *testing.T) {
	t.Parallel()

	// tests lists path segments with the recipients each should produce.
	tests := []struct {
		name  string
		parts []string
		want  []string
	}{
		{name: "phone numbers", parts: []string{testRecipient, "+15559876543"}, want: []string{testRecipient, "+15559876543"}},
		{name: "phone number formatting", parts: []string{"+1 (555) 123-4567"}, want: []string{"+1 (555) 123-4567"}},
		{name: "usernames", parts: []string{"u:alice.01", "u:bob.02"}, want: []string{"u:alice.01", "u:bob.02"}},
		{name: "group IDs", parts: []string{"group.Z3JvdXAx", "group.ABCD+EFGH="}, want: []string{"group.Z3JvdXAx", "group.ABCD+EFGH="}},
		{name: "group ID split by slashes", parts: []string{"group.AB", "CD", "EF=="}, want: []string{"group.AB/CD/EF=="}},
		{
			name:  "split group ID before a phone number",
			parts: []string{"group.AB", "CD=", testRecipient},
			want:  []string{"group.AB/CD=", testRecipient},
		},
		{
			name:  "split group ID before a username",
			parts: []string{"group.AB", "CD=", "u:alice.01"},
			want:  []string{"group.AB/CD=", "u:alice.01"},
		},
		{
			name:  "split group ID before a group ID",
			parts: []string{"group.AB", "CD=", "group.EF"},
			want:  []string{"group.AB/CD=", "group.EF"},
		},
		{
			name:  "mixed types",
			parts: []string{testRecipient, "group.Z3JvdXAx", "+15559876543", "u:alice.01"},
			want:  []string{testRecipient, "group.Z3JvdXAx", "+15559876543", "u:alice.01"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recipients, err := parseRecipients(tt.parts)

			require.NoError(t, err)
			assert.Equal(t, tt.want, recipients)
		})
	}
}

// TestParseRecipientsErrors verifies that an empty list and any invalid
// recipient are rejected.
func TestParseRecipientsErrors(t *testing.T) {
	t.Parallel()

	// tests lists path segments with the error each should produce.
	tests := []struct {
		wantErr error
		name    string
		parts   []string
	}{
		{name: "no segments", parts: []string{}, wantErr: ErrNoRecipients},
		{name: "invalid recipient", parts: []string{"alice"}, wantErr: ErrInvalidRecipient},
		{name: "invalid after a valid one", parts: []string{testRecipient, "alice"}, wantErr: ErrInvalidRecipient},
		{name: "empty username", parts: []string{"u:"}, wantErr: ErrInvalidRecipient},
		{name: "invalid group ID", parts: []string{"group.AB!"}, wantErr: ErrInvalidRecipient},
		{name: "empty group ID", parts: []string{"group."}, wantErr: ErrInvalidRecipient},
		{name: "empty segment", parts: []string{testRecipient, ""}, wantErr: ErrInvalidRecipient},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseRecipients(tt.parts)

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// TestBatchRecipients verifies that phone numbers share the first batch,
// usernames the next, and each group gets its own batch.
//
// The recipient counts must give the same number of batches, because the send
// budget is taken from them. An invalid recipient fails the batching.
func TestBatchRecipients(t *testing.T) {
	t.Parallel()

	// tests lists recipients with the batches each should produce.
	tests := []struct {
		name       string
		recipients []string
		want       [][]string
		wantErr    error
	}{
		{name: "none"},
		{name: "phone numbers", recipients: []string{testRecipient, "+15559876543"}, want: [][]string{{testRecipient, "+15559876543"}}},
		{name: "groups", recipients: []string{"group.Z3JvdXAx", "group.Z3JvdXAy"}, want: [][]string{{"group.Z3JvdXAx"}, {"group.Z3JvdXAy"}}},
		{name: "usernames", recipients: []string{"u:alice.01", "u:bob.02"}, want: [][]string{{"u:alice.01", "u:bob.02"}}},
		{
			name:       "mixed types",
			recipients: []string{"group.Z3JvdXAx", "u:alice.01", testRecipient, "u:bob.02", "+15559876543"},
			want:       [][]string{{testRecipient, "+15559876543"}, {"u:alice.01", "u:bob.02"}, {"group.Z3JvdXAx"}},
		},
		{name: "invalid recipient", recipients: []string{testRecipient, "alice"}, wantErr: ErrInvalidRecipient},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			batches, err := batchRecipients(tt.recipients)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, batches)

			if tt.wantErr == nil {
				assert.Equal(t, len(tt.want), countRecipients(tt.recipients).batches(), "batch count")
			}
		})
	}
}

// TestRecipientValidation verifies which strings count as phone numbers,
// group IDs, and usernames, and the kind each recipient gets.
func TestRecipientValidation(t *testing.T) {
	t.Parallel()

	// tests lists strings with the kind of recipient each should be.
	tests := []struct {
		value string
		want  recipientKind
	}{
		{value: testRecipient, want: phoneRecipient},
		{value: "15551234567", want: phoneRecipient},
		{value: "+1 (555) 123-4567", want: phoneRecipient},
		{value: "+", want: phoneRecipient},
		{value: "\t5\r\n", want: phoneRecipient},
		{value: "5\v", want: invalidRecipient},
		{value: "\uff15", want: invalidRecipient},
		{value: "group.ABCD/EF+GH_-=", want: groupRecipient},
		{value: "u:alice.01", want: usernameRecipient},
		{value: "u:", want: invalidRecipient},
		{value: "group.", want: invalidRecipient},
		{value: "group.AB!", want: invalidRecipient},
		{value: "alice", want: invalidRecipient},
		{value: "", want: invalidRecipient},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want == phoneRecipient, isValidPhoneNumber(tt.value), "phone number")
			assert.Equal(t, tt.want == groupRecipient, isValidGroupID(tt.value), "group ID")
			assert.Equal(t, tt.want == usernameRecipient, isValidUsername(tt.value), "username")
			assert.Equal(t, tt.want, kindOf(tt.value), "kind")
		})
	}
}
