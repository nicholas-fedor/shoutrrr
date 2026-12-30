package mqtt_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nicholas-fedor/mqtt-client/mqtttest"
	"github.com/nicholas-fedor/mqtt-client/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/push/mqtt"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// syncBuffer is a log output. The client logs on its own goroutine, which can write
// while a test reads.
type syncBuffer struct {
	// buffer holds the output.
	buffer bytes.Buffer
	// mu guards buffer.
	mu sync.Mutex
}

// warningContexts is a slog handler that keeps the test value of each warning's context.
type warningContexts struct {
	// values holds the values.
	values []any
	// mu guards values.
	mu sync.Mutex
}

// sendKey identifies the test value in the context of a send.
type sendKey struct{}

// Values that the tests share.
const (
	// brokerURL is the service URL of the in-process broker. The missing port selects
	// the default one.
	brokerURL = "mqtt://broker.example.invalid/test/topic"
	// generatedClientID matches a client ID that the service has chosen.
	generatedClientID = `^shoutrrr[A-Z2-7]{12}$`
	// idleTimeout is how long a connection stays open without sends.
	idleTimeout = 60 * time.Second
)

// TestIntegrationLogin verifies that the first send connects to the address of the URL,
// with its client ID and its login. The service sends a password without a username,
// which MQTT 5 allows. It leaves out an empty username or password.
func TestIntegrationLogin(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the address and the login.
	tests := []struct {
		username *string
		name     string
		rawURL   string
		address  string
		clientID string
		password packet.Secret
	}{
		{name: "none", rawURL: brokerURL, address: "broker.example.invalid:1883", clientID: generatedClientID},
		{
			name: "username and password", rawURL: "mqtt://user:pass@broker.example.invalid/t",
			address: "broker.example.invalid:1883", clientID: generatedClientID, username: new("user"), password: packet.Secret("pass"),
		},
		{
			name: "percent-encoded", rawURL: "mqtt://user%40domain:pass%40word@broker.example.invalid/t",
			address: "broker.example.invalid:1883", clientID: generatedClientID, username: new("user@domain"), password: packet.Secret("pass@word"),
		},
		{
			name: "password alone", rawURL: "mqtt://:token@broker.example.invalid/t",
			address: "broker.example.invalid:1883", clientID: generatedClientID, password: packet.Secret("token"),
		},
		{
			name: "username alone", rawURL: "mqtt://user@broker.example.invalid/t",
			address: "broker.example.invalid:1883", clientID: generatedClientID, username: new("user"),
		},
		{name: "client ID", rawURL: brokerURL + "?clientid=app", address: "broker.example.invalid:1883", clientID: "^app$"},
		{name: "omitted host", rawURL: "mqtt:///t", address: "localhost:1883", clientID: generatedClientID},
		{name: "IPv6 broker", rawURL: "mqtt://[2001:db8::1]:1884/t", address: "[2001:db8::1]:1884", clientID: generatedClientID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				require.NoError(t, newService(t, tt.rawURL, broker.Dial, t.Output()).Send("message", nil))

				conns := broker.Conns()
				require.Len(t, conns, 1)
				assert.Equal(t, tt.address, conns[0].Address)

				connect := conns[0].Received[*packet.Connect]()[0]
				assert.Regexp(t, tt.clientID, connect.ClientID)
				assert.Equal(t, tt.username, connect.Username)
				assert.Equal(t, tt.password, connect.Password)
			})
		})
	}
}

// TestIntegrationPublish verifies that a message reaches the broker with the topic, the
// QoS and the retain flag of the URL, on both versions of MQTT. The params of a send
// override the URL without a change to the config.
func TestIntegrationPublish(t *testing.T) {
	t.Parallel()

	// tests lists service URLs and params with the packet.
	tests := []struct {
		params *types.Params
		name   string
		rawURL string
		want   packet.Publish
	}{
		{name: "defaults", rawURL: brokerURL, want: packet.Publish{Topic: "test/topic"}},
		{name: "QoS 1", rawURL: brokerURL + "?qos=1", want: packet.Publish{Topic: "test/topic", QoS: 1}},
		{name: "QoS 2", rawURL: brokerURL + "?qos=2", want: packet.Publish{Topic: "test/topic", QoS: 2}},
		{name: "retained", rawURL: brokerURL + "?retained=yes", want: packet.Publish{Topic: "test/topic", Retain: true}},
		{
			name: "params", rawURL: brokerURL, params: &types.Params{"qos": "2", "retained": "yes"},
			want: packet.Publish{Topic: "test/topic", QoS: 2, Retain: true},
		},
		{name: "topic with a leading slash", rawURL: "mqtt://broker.example.invalid//home/alerts", want: packet.Publish{Topic: "/home/alerts"}},
	}

	for _, tt := range tests {
		for _, version := range []packet.Version{packet.V5, packet.V311} {
			t.Run(tt.name+" on "+version.String(), func(t *testing.T) {
				t.Parallel()

				synctest.Test(t, func(t *testing.T) {
					broker := mqtttest.NewBroker(t)
					broker.Version = version
					service := newService(t, tt.rawURL, broker.Dial, t.Output())
					config := *service.Config

					require.NoError(t, service.Send("Hello, MQTT!", tt.params))
					synctest.Wait()

					conns := broker.Conns()
					publishes := conns[len(conns)-1].Received[*packet.Publish]()
					require.Len(t, publishes, 1)

					got, want := *publishes[0], tt.want
					want.Payload = []byte("Hello, MQTT!")
					want.PacketID = got.PacketID
					assert.Equal(t, want, got)
					assert.Equal(t, config, *service.Config)
				})
			})
		}
	}
}

// TestIntegrationParamsPort verifies that the params of a send select the default port of
// the connection they ask for, unless the URL or the config names a port.
func TestIntegrationParamsPort(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, params and changes to the config with the address.
	tests := []struct {
		change func(config *mqtt.Config)
		params types.Params
		name   string
		rawURL string
		want   string
	}{
		{
			name: "WebSocket", rawURL: "mqtt://broker.example.invalid/t", params: types.Params{"websocketpath": "/mqtt"},
			want: "broker.example.invalid:80",
		},
		{
			name: "WebSocket with TLS", rawURL: "mqtts://broker.example.invalid/t", params: types.Params{"websocketpath": "/mqtt"},
			want: "broker.example.invalid:443",
		},
		{
			name: "TLS", rawURL: "mqtt://broker.example.invalid/t", params: types.Params{"disabletls": "no"},
			want: "broker.example.invalid:8883",
		},
		{
			name: "port in the URL", rawURL: "mqtt://broker.example.invalid:1883/t", params: types.Params{"websocketpath": "/mqtt"},
			want: "broker.example.invalid:1883",
		},
		{
			name: "port set in code", rawURL: "mqtt://broker.example.invalid/t", params: types.Params{"websocketpath": "/mqtt"},
			change: func(config *mqtt.Config) { config.Port = 8083 },
			want:   "broker.example.invalid:8083",
		},
		{
			name: "default port set in code", rawURL: "mqtt://broker.example.invalid/t", params: types.Params{"websocketpath": "/mqtt"},
			change: func(config *mqtt.Config) { config.Port = mqtt.DefaultPort },
			want:   "broker.example.invalid:1883",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var dialed dialRecord

			// The send ends at once, because an unverified certificate is permanent.
			service := newService(t, tt.rawURL, func(_ context.Context, _, address string) (net.Conn, error) {
				dialed.add(address)

				return nil, &tls.CertificateVerificationError{UnverifiedCertificates: nil, Err: errors.New("no broker")}
			}, t.Output())

			if tt.change != nil {
				tt.change(service.Config)
			}

			config := *service.Config

			require.ErrorContains(t, service.Send("message", &tt.params), "no broker")
			assert.Equal(t, []string{tt.want}, dialed.list())
			assert.Equal(t, config, *service.Config)
		})
	}
}

// TestIntegrationPayload verifies that a message reaches the broker byte for byte.
func TestIntegrationPayload(t *testing.T) {
	t.Parallel()

	every := make([]byte, 256)
	for i := range every {
		every[i] = byte(i)
	}

	// tests lists messages by name.
	tests := map[string]string{
		"empty":            "",
		"1 MiB":            strings.Repeat("x", 1<<20),
		"unicode":          "Hello 👋 世界 こんにちは مرحبا بالعالم Привет мир Test™ © • ★ ♠",
		"white space":      " \tLine1\nLine2\r\n\n ",
		"every byte value": string(every),
	}

	for name, message := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				require.NoError(t, newService(t, brokerURL, broker.Dial, t.Output()).Send(message, nil))
				synctest.Wait()

				assert.Equal(t, []string{message}, payloads(broker.Conns()[0]))
			})
		})
	}
}

// TestIntegrationConcurrentSends verifies that sends at the same time share the
// connection that one of them opens.
func TestIntegrationConcurrentSends(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

		// sends is the number of sends.
		const sends = 20

		errs := make(chan error, sends)
		for range sends {
			go func() { errs <- service.Send("message", nil) }()
		}

		for range sends {
			require.NoError(t, <-errs)
		}

		conns := broker.Conns()
		require.Len(t, conns, 1)
		assert.Len(t, conns[0].Received[*packet.Publish](), sends)
	})
}

// TestIntegrationReasonCodes verifies what a send makes of the broker's answer to a
// message.
//
// A failure is a PublishError with the code and the reason, without the password that
// the reason repeats. Any other code is a remark, which is logged. Packet Identifier not
// found in a PUBCOMP is a success, because the broker has the message by then.
func TestIntegrationReasonCodes(t *testing.T) {
	t.Parallel()

	// tests lists the answers to a message at QoS 1, or at QoS 2 when there is a PUBCOMP
	// or a PUBREC.
	tests := []struct {
		answer packet.Packet
		want   *mqtt.PublishError
		name   string
		log    string
	}{
		{name: "success", answer: &packet.PubAck{ReasonCode: packet.Success}},
		{
			name: "no subscribers", answer: &packet.PubAck{ReasonCode: packet.NoMatchingSubscribers},
			log: "WARN publish completed with a reason code code=16",
		},
		{
			name: "refused without a reason", answer: &packet.PubAck{ReasonCode: packet.QuotaExceeded},
			want: &mqtt.PublishError{ReasonCode: 0x97},
		},
		{
			name: "refused with a reason",
			answer: &packet.PubAck{
				ReasonCode: packet.NotAuthorized, Properties: &packet.Properties{ReasonString: "user:hunter2 may not\nwrite"},
			},
			want: &mqtt.PublishError{ReasonCode: 0x87, ReasonString: "user:[redacted] may not write"},
		},
		{
			name: "refused at QoS 2",
			answer: &packet.PubRec{
				ReasonCode: packet.NotAuthorized, Properties: &packet.Properties{ReasonString: "hunter2 may not write"},
			},
			want: &mqtt.PublishError{ReasonCode: 0x87, ReasonString: "[redacted] may not write"},
		},
		{name: "unknown at the end of QoS 2", answer: &packet.PubComp{ReasonCode: packet.PacketIdentifierNotFound}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var logs syncBuffer

				qos := "2"
				if tt.answer.Type() == packet.TypePubAck {
					qos = "1"
				}

				broker := mqtttest.NewBroker(t)
				broker.Answer = answerMessage(tt.answer)
				service := newService(t, "mqtt://user:hunter2@broker.example.invalid/test/topic?qos="+qos, broker.Dial, &logs)

				err := service.Send("message", nil)

				if tt.want == nil {
					require.NoError(t, err)
				} else {
					got, ok := errors.AsType[mqtt.PublishError](err)
					require.True(t, ok, "error %v is not a PublishError", err)
					assert.Equal(t, *tt.want, got)
				}

				assert.Equal(t, tt.log, strings.Join(warnings(logs.String())[1:], "\n"))
			})
		})
	}
}

// TestIntegrationRefusedLogin verifies that a send fails at once when the broker refuses
// the login, on both versions of MQTT. The error has the reason, without the credential
// that the broker repeats.
func TestIntegrationRefusedLogin(t *testing.T) {
	t.Parallel()

	// tests lists logins with the error.
	tests := []struct {
		name     string
		userinfo string
		reason   string
		want     string
		version  packet.Version
	}{
		{
			name: "password", userinfo: "user:hunter2@", version: packet.V5, reason: "user/hunter2 is unknown",
			want: `broker refused the connection: Bad User Name or Password (0x86): "user/[redacted] is unknown"`,
		},
		{
			name: "token as the username", userinfo: "t0ken@", version: packet.V5, reason: "t0ken is unknown",
			want: `broker refused the connection: Bad User Name or Password (0x86): "[redacted] is unknown"`,
		},
		{
			name: "3.1.1", userinfo: "user:hunter2@", version: packet.V311,
			want: "broker refused the connection: Bad User Name or Password (0x86)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var logs syncBuffer

				refusal := &packet.ConnAck{ReasonCode: packet.BadUserNameOrPassword}
				if tt.reason != "" {
					refusal.Properties = &packet.Properties{ReasonString: tt.reason}
				}

				broker := mqtttest.NewBroker(t)
				broker.Version = tt.version
				broker.Answer = answerLogin(refusal)
				service := newService(t, "mqtt://"+tt.userinfo+"broker.example.invalid/t", broker.Dial, &logs)

				start := time.Now()
				err := service.Send("message", nil)

				require.EqualError(t, err, "connecting to MQTT broker: "+tt.want)
				assert.Zero(t, time.Since(start))
				assert.Equal(t, "WARN sending without TLS\n", logs.String())
			})
		})
	}
}

// TestIntegrationLoggedRefusal verifies that the credential of the login stays out of the
// log when the broker repeats it in a packet that no send is waiting for.
//
// The broker is busy at first, which the client logs before it tries again. It then ends
// the connection with a remark.
func TestIntegrationLoggedRefusal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logs syncBuffer

		broker := mqtttest.NewBroker(t)
		broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
			first := broker.Conns()[0] == conn

			switch received.(type) {
			case *packet.Connect:
				if first {
					conn.Send(&packet.ConnAck{
						ReasonCode: packet.ServerBusy, Properties: &packet.Properties{ReasonString: "hunter2 has to wait"},
					})

					return
				}
			case *packet.Publish:
				conn.Send(&packet.Disconnect{
					ReasonCode: packet.AdministrativeAction, Properties: &packet.Properties{ReasonString: "bye hunter2"},
				})

				return
			default:
			}

			conn.Accept(received)
		}

		service := newService(t, "mqtt://user:hunter2@broker.example.invalid/t", broker.Dial, &logs)

		require.NoError(t, service.Send("message", nil))
		synctest.Wait()

		assert.Equal(t, strings.Join([]string{
			"WARN sending without TLS",
			`WARN MQTT client error error="broker refused the connection: Server busy (0x89): \"[redacted] has to wait\""`,
			`WARN connection ended error="connection lost: broker ended the connection: Administrative action (0x98): \"bye [redacted]\""`,
		}, "\n"), strings.Join(warnings(logs.String()), "\n"))
	})
}

// TestIntegrationLostMessageError verifies that a send that runs out of time tells why
// the broker ended the connection, without the password that the broker repeats.
func TestIntegrationLostMessageError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Answer = answerMessages(&packet.Disconnect{
			ReasonCode: packet.QuotaExceeded, Properties: &packet.Properties{ReasonString: "hunter2 sends too much"},
		})

		service := newService(t, "mqtt://user:hunter2@broker.example.invalid/t?qos=1", broker.Dial, t.Output())

		err := service.Send("message", nil)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, `Quota exceeded (0x97): "[redacted] sends too much"`)
		assert.NotContains(t, err.Error(), "hunter2")
	})
}

// TestIntegrationPasswordAloneOn311 verifies that a password without a username fails at
// once on a broker with MQTT 3.1.1, which has no such login.
func TestIntegrationPasswordAloneOn311(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Version = packet.V311
		service := newService(t, "mqtt://:token@broker.example.invalid/t", broker.Dial, t.Output())

		start := time.Now()
		err := service.Send("message", nil)

		require.ErrorContains(t, err, "connecting to MQTT broker: ")
		require.ErrorContains(t, err, "user name")
		assert.NotContains(t, err.Error(), "token")
		assert.Zero(t, time.Since(start))
	})
}

// TestIntegrationTimeouts verifies that a send gives the connection and the message 10
// seconds together, and that the end of its context ends it earlier.
func TestIntegrationTimeouts(t *testing.T) {
	t.Parallel()

	errDown := errors.New("broker is down")

	// tests lists a broker's behavior with the time and the error of a send at QoS 1. A
	// time to live is the time after which the test cancels the send.
	tests := []struct {
		answer     func(conn *mqtttest.Conn, received packet.Packet)
		dialErr    error
		wantErr    error
		name       string
		wantPrefix string
		timeToLive time.Duration
		wantTime   time.Duration
	}{
		{
			name: "unreachable", dialErr: errDown, wantErr: errDown,
			wantPrefix: "connecting to MQTT broker: context deadline exceeded: ", wantTime: 10 * time.Second,
		},
		{
			name: "no answer to the login", answer: answerLogin(nil), wantErr: context.DeadlineExceeded,
			wantPrefix: "connecting to MQTT broker: ", wantTime: 10 * time.Second,
		},
		{
			name:    "no answer to the message after a slow login",
			wantErr: context.DeadlineExceeded,
			answer: func(conn *mqtttest.Conn, received packet.Packet) {
				switch received.(type) {
				case *packet.Connect:
					time.Sleep(4 * time.Second)
				case *packet.Publish:
					return
				default:
				}

				conn.Accept(received)
			},
			wantPrefix: `publishing to MQTT topic "test/topic": `, wantTime: 10 * time.Second,
		},
		{
			name: "canceled during the login", answer: answerLogin(nil), timeToLive: time.Second,
			wantErr: context.Canceled, wantPrefix: "connecting to MQTT broker: ", wantTime: time.Second,
		},
		{
			name: "canceled during the message", answer: answerMessage(nil), timeToLive: time.Second,
			wantErr: context.Canceled, wantPrefix: `publishing to MQTT topic "test/topic": `, wantTime: time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				if tt.answer != nil {
					broker.Answer = tt.answer
				}

				dial := broker.Dial
				if tt.dialErr != nil {
					dial = func(context.Context, string, string) (net.Conn, error) { return nil, tt.dialErr }
				}

				service := newService(t, brokerURL+"?qos=1", dial, t.Output())

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				if tt.timeToLive != 0 {
					time.AfterFunc(tt.timeToLive, cancel)
				}

				start := time.Now()
				err := service.SendContext(ctx, "message", nil)

				require.ErrorIs(t, err, tt.wantErr)
				assert.True(t, strings.HasPrefix(err.Error(), tt.wantPrefix), "error %q does not start with %q", err, tt.wantPrefix)
				assert.Equal(t, tt.wantTime, time.Since(start))
			})
		})
	}
}

// TestIntegrationPacketSizeLimit verifies that a message larger than the broker accepts
// fails without being sent, and that the connection stays in use. The test topic makes a
// packet at QoS 0 15 bytes larger than its payload. One at QoS 1 has 2 more bytes for its
// identifier.
func TestIntegrationPacketSizeLimit(t *testing.T) {
	t.Parallel()

	// tests lists sizes of a payload for a limit of 100 bytes.
	tests := []struct {
		name    string
		query   string
		payload int
		wantErr bool
	}{
		{name: "at the limit", payload: 85},
		{name: "above the limit", payload: 86, wantErr: true},
		{name: "at the limit with an identifier", query: "?qos=1", payload: 83},
		{name: "above the limit with an identifier", query: "?qos=1", payload: 84, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Answer = answerLogin(&packet.ConnAck{Properties: &packet.Properties{MaximumPacketSize: 100}})
				service := newService(t, brokerURL+tt.query, broker.Dial, t.Output())
				message := strings.Repeat("a", tt.payload)
				want := []string{message, "after"}

				err := service.Send(message, nil)
				if tt.wantErr {
					require.ErrorIs(t, err, mqtt.ErrMessageTooLarge)
					require.ErrorContains(t, err, "101 bytes")

					want = want[1:]
				} else {
					require.NoError(t, err)
				}

				require.NoError(t, service.Send("after", nil))
				synctest.Wait()

				conns := broker.Conns()
				require.Len(t, conns, 1)
				assert.Equal(t, want, payloads(conns[0]))
			})
		})
	}
}

// TestIntegrationBrokerPacketLimit verifies that the client accepts packets of up to 1 MiB
// and ends the connection for a larger one. The error of the send then tells why, and does
// not say that the message is too large.
func TestIntegrationBrokerPacketLimit(t *testing.T) {
	t.Parallel()

	const (
		limit = 1 << 20
		// largest is the payload of a PUBLISH packet of 1 MiB with a topic of one letter.
		// On 3.1.1 it can have one more byte, because the packet has no properties.
		largest = limit - 8
	)

	largeLogin := &packet.ConnAck{SessionPresent: true, Properties: &packet.Properties{
		UserProperties: slices.Repeat([]packet.UserProperty{{Value: strings.Repeat("a", 65535)}}, 16),
	}}

	// tests lists what the broker does, with the start of the error and its reason for each.
	tests := []struct {
		answer     func(conn *mqtttest.Conn, received packet.Packet)
		name       string
		wantPrefix string
		wantReason string
		version    packet.Version
	}{
		{
			name: "at the limit", version: packet.V5,
			answer: answerMessages(&packet.Publish{Topic: "t", Payload: make([]byte, largest)}, &packet.PubAck{PacketID: 1}),
		},
		{
			name: "above the limit", version: packet.V5,
			answer:     answerMessages(&packet.Publish{Topic: "t", Payload: make([]byte, largest+1)}),
			wantPrefix: `publishing to MQTT topic "test/topic": `,
			wantReason: "reading PUBLISH: packet too large: 1048577 bytes with a limit of 1048576",
		},
		{
			// The message fails with the connection, before the context of the send ends.
			name: "above the limit without a session", version: packet.V5,
			answer: func(conn *mqtttest.Conn, received packet.Packet) {
				if received.Type() == packet.TypePublish {
					conn.Send(&packet.Publish{Topic: "t", Payload: make([]byte, largest+1)})

					return
				}

				answerLogin(&packet.ConnAck{Properties: &packet.Properties{SessionExpiryInterval: new(uint32)}})(conn, received)
			},
			wantPrefix: `publishing to MQTT topic "test/topic": `,
			wantReason: "reading PUBLISH: packet too large: 1048577 bytes with a limit of 1048576",
		},
		{
			name: "at the limit on 3.1.1", version: packet.V311,
			answer: answerMessages(&packet.Publish{Topic: "t", Payload: make([]byte, largest+1)}, &packet.PubAck{PacketID: 1}),
		},
		{
			name: "above the limit on 3.1.1", version: packet.V311,
			answer:     answerMessages(&packet.Publish{Topic: "t", Payload: make([]byte, largest+2)}),
			wantPrefix: `publishing to MQTT topic "test/topic": `,
			wantReason: "reading PUBLISH: packet too large: 1048577 bytes with a limit of 1048576",
		},
		{
			name: "answer to the first login", version: packet.V5, answer: answerLogin(largeLogin),
			wantPrefix: "connecting to MQTT broker: ",
			wantReason: "reading CONNACK: packet too large: 1048649 bytes with a limit of 1048576",
		},
		{
			name: "answer to a later login", version: packet.V5, answer: dropFirst(*largeLogin),
			wantPrefix: `publishing to MQTT topic "test/topic": `,
			wantReason: "reading CONNACK: packet too large: 1048649 bytes with a limit of 1048576",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Version = tt.version
				broker.Answer = tt.answer
				service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

				err := service.Send("message", nil)
				if tt.wantReason == "" {
					require.NoError(t, err)
					assert.Len(t, broker.Conns(), 1)

					return
				}

				require.ErrorContains(t, err, tt.wantReason)
				require.NotErrorIs(t, err, mqtt.ErrMessageTooLarge)
				assert.True(t, strings.HasPrefix(err.Error(), tt.wantPrefix), "error %q does not start with %q", err, tt.wantPrefix)
			})
		})
	}
}

// TestIntegrationTLS verifies that a connection with TLS checks the certificate of the
// broker, and that a send fails at once when it does not fit. The certificate of the
// test comes from an authority that the client does not know.
func TestIntegrationTLS(t *testing.T) {
	t.Parallel()

	certificates := httptest.NewTLSServer(nil)
	certificate := certificates.TLS.Certificates[0]
	certificates.Close()

	// tests lists queries with the start of the error.
	tests := []struct {
		name    string
		query   string
		wantErr string
	}{
		{name: "verified", wantErr: "connecting to MQTT broker: TLS handshake: tls: failed to verify certificate: "},
		{name: "not verified", query: "?skiptlsverify=yes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
				service := newService(t, "mqtts://broker.example.invalid/t"+tt.query, broker.Dial, t.Output())

				start := time.Now()
				err := service.Send("message", nil)

				assert.Zero(t, time.Since(start))

				if tt.wantErr != "" {
					require.ErrorContains(t, err, tt.wantErr)

					return
				}

				require.NoError(t, err)
				synctest.Wait()
				assert.Equal(t, []string{"message"}, payloads(broker.Conns()[0]))
			})
		})
	}
}

// TestIntegrationInvalidConfig verifies that a send checks a config built in code as
// reading a URL does. An invalid one fails before the connection is opened.
func TestIntegrationInvalidConfig(t *testing.T) {
	t.Parallel()

	// tests lists changes to a valid config with the errors.
	tests := []struct {
		change func(config *mqtt.Config)
		name   string
		want   []error
	}{
		{name: "empty", change: func(config *mqtt.Config) { *config = mqtt.Config{} }, want: []error{mqtt.ErrTopicRequired}},
		{
			name: "host with a port", change: func(config *mqtt.Config) { config.Host = "broker.example.com:1883" },
			want: []error{serviceurl.ErrInvalidHost},
		},
		{name: "wildcard topic", change: func(config *mqtt.Config) { config.Topic = "sensors/+" }, want: []error{mqtt.ErrInvalidTopic}},
		{
			name: "QoS above 2", change: func(config *mqtt.Config) { config.QoS = 3 },
			want: []error{mqtt.ErrInvalidQoS, format.ErrInvalidEnumValue},
		},
		{
			name: "QoS below 0", change: func(config *mqtt.Config) { config.QoS = -1 },
			want: []error{mqtt.ErrInvalidQoS, format.ErrInvalidEnumValue},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			broker := mqtttest.NewBroker(t)
			service := newService(t, brokerURL, broker.Dial, t.Output())
			tt.change(service.Config)

			err := service.Send("message", nil)

			for _, want := range tt.want {
				require.ErrorIs(t, err, want)
			}

			assert.Empty(t, broker.Conns())
		})
	}
}

// TestIntegrationInitializeErrors verifies that Initialize rejects a URL without a topic
// or with a QoS outside the enum.
func TestIntegrationInitializeErrors(t *testing.T) {
	t.Parallel()

	// tests lists invalid URLs with the text of the error.
	tests := map[string]string{
		"mqtt://broker.example.com":           mqtt.ErrTopicRequired.Error(),
		"mqtt://broker.example.com/":          mqtt.ErrTopicRequired.Error(),
		"mqtt://broker.example.com/t?qos=3":   `"qos"`,
		"mqtt://broker.example.com/t?qos=bad": `"qos"`,
	}

	for rawURL, want := range tests {
		t.Run(rawURL, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(rawURL)
			require.NoError(t, err)

			err = (&mqtt.Service{}).Initialize(serviceURL, log.New(t.Output(), "", 0))
			require.ErrorContains(t, err, want)
		})
	}
}

// TestIntegrationWarnings verifies that each warning about the settings of a connection
// is logged once, even when a later send opens the connection again. Initializing the
// service again lets each one appear again.
func TestIntegrationWarnings(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, params and changes to the config with the warnings.
	tests := []struct {
		change func(config *mqtt.Config)
		params *types.Params
		name   string
		rawURL string
		want   []string
	}{
		{name: "plain mqtt", rawURL: "mqtt://broker.example.invalid/t", want: []string{"WARN sending without TLS"}},
		{name: "TLS", rawURL: "mqtts://broker.example.invalid/t"},
		{
			name: "verification skipped", rawURL: "mqtts://broker.example.invalid/t?skiptlsverify=yes",
			want: []string{"WARN skipping TLS certificate verification"},
		},
		{
			name: "deprecated key", rawURL: "mqtts://broker.example.invalid/t?disabletlsverification=no",
			want: []string{"WARN config key is deprecated key=disabletlsverification replacement=skiptlsverify"},
		},
		{
			name: "deprecated key in params", rawURL: "mqtts://broker.example.invalid/t",
			params: &types.Params{"disabletlsverification": "yes"},
			want: []string{
				"WARN config key is deprecated key=disabletlsverification replacement=skiptlsverify",
				"WARN skipping TLS certificate verification",
			},
		},
		{
			name: "deprecated field", rawURL: "mqtts://broker.example.invalid/t",
			change: func(config *mqtt.Config) { config.DisableTLSVerification = true },
			want: []string{
				"WARN config field is deprecated field=DisableTLSVerification replacement=SkipTLSVerify",
				"WARN skipping TLS certificate verification",
			},
		},
		{
			name: "mqtt on the TLS port", rawURL: "mqtt://broker.example.invalid:8883/t",
			want: []string{"WARN no TLS on the port for TLS port=8883", "WARN sending without TLS"},
		},
		{
			name: "mqtts on the plain port", rawURL: "mqtts://broker.example.invalid:1883/t",
			want: []string{"WARN TLS on the port for connections without TLS port=1883"},
		},
		{
			name: "WebSocket on the TLS port", rawURL: "mqtt://broker.example.invalid:443/t?websocketpath=/mqtt",
			want: []string{"WARN no TLS on the port for TLS port=443", "WARN sending without TLS"},
		},
		{
			name: "WebSocket with TLS on the plain port", rawURL: "mqtts://broker.example.invalid:80/t?websocketpath=/mqtt",
			want: []string{"WARN TLS on the port for connections without TLS port=80"},
		},
		{name: "WebSocket on the plain MQTT port", rawURL: "mqtts://broker.example.invalid:1883/t?websocketpath=/mqtt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var logs syncBuffer

				serviceURL, err := url.Parse(tt.rawURL)
				require.NoError(t, err)

				service := &mqtt.Service{}

				// The warnings come before the connection. None of them needs a broker.
				service.SetDialContext(func(context.Context, string, string) (net.Conn, error) {
					return nil, &tls.CertificateVerificationError{UnverifiedCertificates: nil, Err: errors.New("no broker")}
				})

				for range 2 {
					require.NoError(t, service.Initialize(serviceURL, log.New(&logs, "", 0)))

					if tt.change != nil {
						tt.change(service.Config)
					}

					for range 2 {
						require.ErrorContains(t, service.Send("message", tt.params), "no broker")
					}
				}

				assert.Equal(t, slices.Concat(tt.want, tt.want), warnings(logs.String()))
			})
		})
	}
}

// TestIntegrationWarningContext verifies that a warning about the settings of a
// connection carries the context of the send that opens it, though the connection
// outlives the send.
func TestIntegrationWarningContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		recorder := &warningContexts{}
		service := newService(t, brokerURL, mqtttest.NewBroker(t).Dial, t.Output())
		service.SetLogger(types.NewSlogLogger(slog.New(recorder)))

		require.NoError(t, service.SendContext(context.WithValue(t.Context(), sendKey{}, "send"), "message", nil))
		assert.Equal(t, []any{"send"}, recorder.values)
	})
}

// TestIntegrationDebugLog verifies the records of an accepted connection and of a
// message, on both versions of MQTT.
func TestIntegrationDebugLog(t *testing.T) {
	t.Parallel()

	for _, version := range []packet.Version{packet.V5, packet.V311} {
		t.Run(version.String(), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var logs syncBuffer

				broker := mqtttest.NewBroker(t)
				broker.Version = version
				service := newService(t, brokerURL+"?clientid=app", broker.Dial, t.Output())
				service.SetLogger(types.NewSlogLogger(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))

				require.NoError(t, service.Send("message", nil))
				synctest.Wait()

				assert.Contains(t, logs.String(),
					"level=DEBUG msg=connected server=broker.example.invalid:1883 clientid=app version="+version.String()+"\n")
				assert.Contains(t, logs.String(), `level=DEBUG msg="message published" topic=test/topic`+"\n")
			})
		})
	}
}

// answerLogin returns an Answer function with its own answer to a login.
//
// Parameters:
//   - answer: the answer, or nil for none.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func answerLogin(answer *packet.ConnAck) func(conn *mqtttest.Conn, received packet.Packet) {
	return func(conn *mqtttest.Conn, received packet.Packet) {
		switch {
		case received.Type() != packet.TypeConnect:
			conn.Accept(received)
		case answer != nil:
			conn.Send(answer)
		default:
		}
	}
}

// answerMessage returns an Answer function with its own answer to a message.
//
// Parameters:
//   - answer: a PUBACK or a PUBREC for the PUBLISH, a PUBCOMP for the PUBREL, or nil for
//     no answer to the PUBLISH. The function fills in the packet identifier.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func answerMessage(answer packet.Packet) func(conn *mqtttest.Conn, received packet.Packet) {
	return func(conn *mqtttest.Conn, received packet.Packet) {
		switch received := received.(type) {
		case *packet.Publish:
			switch answer := answer.(type) {
			case nil:
				return
			case *packet.PubAck:
				answer.PacketID = received.PacketID
				conn.Send(answer)

				return
			case *packet.PubRec:
				answer.PacketID = received.PacketID
				conn.Send(answer)

				return
			default:
			}
		case *packet.PubRel:
			if answer, ok := answer.(*packet.PubComp); ok {
				answer.PacketID = received.PacketID
				conn.Send(answer)

				return
			}
		default:
		}

		conn.Accept(received)
	}
}

// answerMessages returns an Answer function with its own answers to each message. The
// broker keeps the session, so the client sends the message again after it has lost the
// connection.
//
// Parameters:
//   - answers: the answers.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func answerMessages(answers ...packet.Packet) func(conn *mqtttest.Conn, received packet.Packet) {
	var logins atomic.Int32

	return func(conn *mqtttest.Conn, received packet.Packet) {
		switch received.(type) {
		case *packet.Connect:
			conn.Send(&packet.ConnAck{SessionPresent: logins.Add(1) > 1})
		case *packet.Publish:
			conn.Send(answers...)
		default:
			conn.Accept(received)
		}
	}
}

// newService returns a service for a URL, which is closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//   - dial: the dial function, or nil for the default one.
//   - logs: the log output.
//
// Returns:
//   - *mqtt.Service: the service.
func newService(t *testing.T, rawURL string, dial types.DialContextFunc, logs io.Writer) *mqtt.Service {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	service, logger := &mqtt.Service{}, log.New(logs, "", 0)
	require.NoError(t, service.Initialize(serviceURL, logger))

	service.SetDialContext(dial)

	t.Cleanup(func() {
		_ = service.Close()

		// The client can log on its own goroutine after the close. The output of a test
		// panics once the test has ended.
		logger.SetOutput(io.Discard)
	})

	return service
}

// payloads returns the payloads of the messages on a connection.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - []string: the payloads in order.
func payloads(conn *mqtttest.Conn) []string {
	publishes := conn.Received[*packet.Publish]()
	result := make([]string, 0, len(publishes))

	for _, publish := range publishes {
		result = append(result, string(publish.Payload))
	}

	return result
}

// warnings returns the warnings in a log output.
//
// Parameters:
//   - logs: the output.
//
// Returns:
//   - []string: the lines in order.
func warnings(logs string) []string {
	var lines []string

	for line := range strings.Lines(logs) {
		if strings.HasPrefix(line, "WARN ") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}

	return lines
}

// String returns the output so far.
//
// Returns:
//   - string: the output.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.String()
}

// Write adds to the output.
//
// Parameters:
//   - data: the bytes to add.
//
// Returns:
//   - int: the number of bytes.
//   - error: always nil.
func (b *syncBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.Write(data)
}

// Enabled reports whether a level is a warning or above.
//
// Parameters:
//   - level: the level of a record.
//
// Returns:
//   - bool: true for warnings.
func (*warningContexts) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn
}

// Handle keeps the test value of the context.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - error: always nil.
//
//nolint:gocritic // slog.Handler defines Handle with a Record value.
func (w *warningContexts) Handle(ctx context.Context, _ slog.Record) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.values = append(w.values, ctx.Value(sendKey{}))

	return nil
}

// WithAttrs returns the same handler, because the test needs no attributes.
//
// Returns:
//   - slog.Handler: the handler.
func (w *warningContexts) WithAttrs([]slog.Attr) slog.Handler { return w }

// WithGroup returns the same handler, because the test needs no groups.
//
// Returns:
//   - slog.Handler: the handler.
func (w *warningContexts) WithGroup(string) slog.Handler { return w }
