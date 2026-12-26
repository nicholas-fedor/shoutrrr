package mqtt

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/nicholas-fedor/mqtt-client/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mqttclient "github.com/nicholas-fedor/mqtt-client"
)

// TestPublishErrorMessage verifies that a publish error names its reason code
// in hex and appends a non-empty reason string.
func TestPublishErrorMessage(t *testing.T) {
	t.Parallel()

	// tests lists publish errors with the message each should produce.
	tests := []struct {
		name string
		err  PublishError
		want string
	}{
		{name: "code only", err: PublishError{ReasonCode: 0x80}, want: "MQTT publish failed: reason code 0x80"},
		{name: "code and reason", err: PublishError{ReasonCode: 0x81, ReasonString: "Client identifier not valid"}, want: "MQTT publish failed: reason code 0x81 - Client identifier not valid"},
		{name: "success code", err: PublishError{ReasonCode: 0x00, ReasonString: "Success"}, want: "MQTT publish failed: reason code 0x00 - Success"},
		{name: "highest code", err: PublishError{ReasonCode: 0xFF}, want: "MQTT publish failed: reason code 0xFF"},
		{name: "single hex digit", err: PublishError{ReasonCode: 0x01}, want: "MQTT publish failed: reason code 0x01"},
		{
			name: "special characters",
			err:  PublishError{ReasonCode: 0x8C, ReasonString: "Topic Name invalid: /test/# (wildcards not allowed)"},
			want: "MQTT publish failed: reason code 0x8C - Topic Name invalid: /test/# (wildcards not allowed)",
		},
		{name: "whitespace reason", err: PublishError{ReasonCode: 0x20, ReasonString: "   "}, want: "MQTT publish failed: reason code 0x20 -    "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}

// TestBrokerError verifies that an error with a text of the broker loses the credential
// of the login in the broker's own words, and that it still matches the same errors. The
// text is the reason of a refusal or the one that ends a WebSocket connection. An error
// without such a text stays as it is.
func TestBrokerError(t *testing.T) {
	t.Parallel()

	// refusal returns a refused login with a reason and another server.
	refusal := func(reason, server string) error {
		return &mqttclient.ReasonError{
			Reason: reason, ServerReference: server, Packet: packet.TypeConnAck, Code: packet.BadUserNameOrPassword,
		}
	}

	// tests lists errors with the credential of the login and the message that is left.
	tests := []struct {
		err        error
		name       string
		credential string
		want       string
	}{
		{
			name:       "reason",
			err:        refusal("no user has hunter2 as\nthe login", ""),
			credential: "hunter2",
			want:       `broker refused the connection: Bad User Name or Password (0x86): "no user has [redacted] as the login"`,
		},
		{
			name:       "server reference",
			err:        refusal("", "other.example.com?token=hunter2"),
			credential: "hunter2",
			want:       `broker refused the connection: Bad User Name or Password (0x86), use "other.example.com?token=[redacted]"`,
		},
		{
			name:       "words of the client",
			err:        refusal("wrong password", ""),
			credential: "password",
			want:       `broker refused the connection: Bad User Name or Password (0x86): "wrong [redacted]"`,
		},
		{
			name: "no login",
			err:  refusal("log in first", ""),
			want: `broker refused the connection: Bad User Name or Password (0x86): "log in first"`,
		},
		{
			name:       "behind the end of a context",
			err:        fmt.Errorf("waiting: %w: %w", context.DeadlineExceeded, refusal("not hunter2", "")),
			credential: "hunter2",
			want:       `waiting: context deadline exceeded: broker refused the connection: Bad User Name or Password (0x86): "not [redacted]"`,
		},
		{
			name:       "no refusal",
			err:        errors.New("dial hunter2.example.com: no route to host"),
			credential: "hunter2",
			want:       "dial hunter2.example.com: no route to host",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := brokerError(tt.err, tt.credential)

			require.EqualError(t, got, tt.want)
			assert.Equal(t, errors.Is(tt.err, context.DeadlineExceeded), errors.Is(got, context.DeadlineExceeded))
		})
	}

	require.NoError(t, brokerError(nil, "hunter2"))
}
