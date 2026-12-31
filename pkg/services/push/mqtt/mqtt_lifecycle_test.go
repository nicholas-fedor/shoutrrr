package mqtt_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nicholas-fedor/mqtt-client/mqtttest"
	"github.com/nicholas-fedor/mqtt-client/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/push/mqtt"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// breakableConn is a connection whose next write can be made to fail.
type breakableConn struct {
	net.Conn

	// broken makes the next write fail when it is set.
	broken *atomic.Bool
}

// TestConnectionIsReused verifies that a connection outlives the budget of the send that
// opened it, and that later sends use it too.
func TestConnectionIsReused(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, broker.Dial, t.Output())

		require.NoError(t, service.Send("first", nil))

		time.Sleep(types.DefaultSendTimeout + time.Second)

		require.NoError(t, service.Send("second", nil))
		synctest.Wait()

		conns := broker.Conns()
		require.Len(t, conns, 1)
		assert.Equal(t, []string{"first", "second"}, payloads(conns[0]))
		assert.Empty(t, conns[0].Received[*packet.Disconnect]())
	})
}

// TestIdleConnectionIsClosed verifies that a connection is disconnected once no send has
// used it for 60 seconds. Each send starts that time again. The next send opens a new
// connection.
func TestIdleConnectionIsClosed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, broker.Dial, t.Output())

		for range 2 {
			require.NoError(t, service.Send("message", nil))

			time.Sleep(idleTimeout - time.Second)
			synctest.Wait()
		}

		first := broker.Conns()[0]
		assert.Empty(t, first.Received[*packet.Disconnect](), "the connection must stay open before the idle timeout")

		time.Sleep(time.Second)
		synctest.Wait()

		assert.Len(t, first.Received[*packet.Disconnect](), 1)

		require.NoError(t, service.Send("after", nil))
		synctest.Wait()

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Equal(t, []string{"after"}, payloads(conns[1]))
	})
}

// TestSendLongerThanIdleTimeout verifies that a connection does not count as idle while
// a send uses it. The broker answers the pings of the client. It acknowledges the
// message only after two minutes.
func TestSendLongerThanIdleTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		broker := mqtttest.NewBroker(t)
		broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
			switch received := received.(type) {
			case *packet.Publish:
				if string(received.Payload) == "slow" {
					return
				}
			case *packet.PingReq:
				if time.Since(start) > 2*idleTimeout {
					publishes := conn.Received[*packet.Publish]()

					conn.Send(&packet.PubAck{PacketID: publishes[len(publishes)-1].PacketID}, &packet.PingResp{})

					return
				}
			default:
			}

			conn.Accept(received)
		}
		service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

		require.NoError(t, service.Send("first", nil))

		ctx, cancel := context.WithTimeout(t.Context(), 3*idleTimeout)
		defer cancel()

		require.NoError(t, service.SendContext(ctx, "slow", nil))
		assert.Len(t, broker.Conns(), 1)
	})
}

// TestEndedSendOpensNoConnection verifies that a send whose context has already ended
// opens no connection. A caller that closes the service once it stops waiting for the
// send, as the router's Route does, would otherwise miss a connection that the late send
// opens.
func TestEndedSendOpensNoConnection(t *testing.T) {
	t.Parallel()

	broker := mqtttest.NewBroker(t)
	service := newService(t, brokerURL, broker.Dial, t.Output())

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, service.SendContext(ctx, "message", nil), context.Canceled)
	assert.Empty(t, broker.Conns())
}

// TestFailedConnectionIsGivenUp verifies that a send opens a connection with its own
// settings after an earlier send could not open one with other settings.
func TestFailedConnectionIsGivenUp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
			if connect, ok := received.(*packet.Connect); ok && connect.ClientID == "unknown" {
				conn.Send(&packet.ConnAck{ReasonCode: packet.NotAuthorized})

				return
			}

			conn.Accept(received)
		}
		service := newService(t, brokerURL, broker.Dial, t.Output())

		require.ErrorContains(t, service.Send("first", &types.Params{"clientid": "unknown"}), "Not authorized")
		require.NoError(t, service.Send("second", nil))
		synctest.Wait()

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Equal(t, []string{"second"}, payloads(conns[1]))
	})
}

// TestClose verifies that Close disconnects without a warning, that it can be called
// again, and that a later send opens a new connection.
func TestClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logs syncBuffer

		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, broker.Dial, &logs)

		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Close())
		require.NoError(t, service.Close())
		synctest.Wait()

		assert.Equal(t, []string{"WARN sending without TLS"}, warnings(logs.String()))

		conns := broker.Conns()
		require.Len(t, conns, 1)
		assert.Len(t, conns[0].Received[*packet.Disconnect](), 1)

		require.NoError(t, service.Send("second", nil))
		assert.Len(t, broker.Conns(), 2)
	})
}

// TestCloseWaitsForSend verifies that Close lets a send that uses the connection finish
// before it disconnects. A send that starts meanwhile gets a new connection after that.
//
// The two connections must not be open at once. That includes the login that ends a session
// with MQTT 3.1.1.
func TestCloseWaitsForSend(t *testing.T) {
	t.Parallel()

	// tests lists the versions of MQTT with the number of logins.
	tests := []struct {
		name    string
		version packet.Version
		logins  int
	}{
		{name: "MQTT 5", version: packet.V5, logins: 2},
		{name: "MQTT 3.1.1", version: packet.V311, logins: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				held := make(chan struct{})
				broker := mqtttest.NewBroker(t)
				broker.Version = tt.version
				broker.Answer = oneAtATime(t, broker, hold(held))
				service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

				first, closed, second := make(chan error, 1), make(chan error, 1), make(chan error, 1)

				go func() { first <- service.Send("held", nil) }()

				time.Sleep(time.Second)

				go func() { closed <- service.Close() }()

				synctest.Wait()

				go func() { second <- service.Send("during close", nil) }()

				time.Sleep(time.Second)

				assert.Len(t, broker.Conns(), 1, "the send must wait for the close")
				assert.Empty(t, broker.Conns()[0].Received[*packet.Disconnect](), "Close must wait for the send")

				close(held)
				require.NoError(t, <-first)
				require.NoError(t, <-closed)
				require.NoError(t, <-second)

				conns := broker.Conns()
				require.Len(t, conns, tt.logins)
				assert.Len(t, conns[0].Received[*packet.Disconnect](), 1)
				assert.Equal(t, []string{"during close"}, payloads(conns[tt.logins-1]))
			})
		})
	}
}

// TestSendDuringIdleClose verifies that a send that starts while an idle connection is
// being closed waits for that too. A broker with MQTT 3.1.1 takes another login to end the
// session.
func TestSendDuringIdleClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Version = packet.V311
		broker.Answer = oneAtATime(t, broker, (*mqtttest.Conn).Accept)
		service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

		require.NoError(t, service.Send("before", nil))

		time.Sleep(idleTimeout)
		synctest.Wait()

		require.NoError(t, service.Send("during close", nil))

		conns := broker.Conns()
		require.Len(t, conns, 3)
		assert.Equal(t, []string{"during close"}, payloads(conns[2]))
	})
}

// TestSendEndsDuringClose verifies that a send that waits for a close ends with its
// context, and that it opens no connection. The next send still waits for the close.
func TestSendEndsDuringClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held := make(chan struct{})
		broker := mqtttest.NewBroker(t)
		broker.Answer = hold(held)
		service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

		first, closed, next := make(chan error, 1), make(chan error, 1), make(chan error, 1)

		go func() { first <- service.Send("held", nil) }()

		synctest.Wait()

		go func() { closed <- service.Close() }()

		synctest.Wait()

		cause := errors.New("caller has left")

		ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, cause)
		defer cancel()

		require.ErrorIs(t, service.SendContext(ctx, "during close", nil), cause)

		go func() { next <- service.Send("next", nil) }()

		synctest.Wait()
		assert.Len(t, broker.Conns(), 1)

		close(held)
		require.NoError(t, <-first)
		require.NoError(t, <-closed)
		require.NoError(t, <-next)

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Equal(t, []string{"next"}, payloads(conns[1]))
	})
}

// TestCloseTimeout verifies that Close gives up after 5 seconds on a broker that has
// stopped reading.
func TestCloseTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held := make(chan struct{})
		broker := mqtttest.NewBroker(t)
		broker.Answer = hold(held)
		service := newService(t, brokerURL, broker.Dial, t.Output())

		t.Cleanup(func() { close(held) })

		require.NoError(t, service.Send("held", nil))

		start := time.Now()
		err := service.Close()

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, "disconnecting from MQTT broker: ")
		assert.Equal(t, 5*time.Second, time.Since(start))
	})
}

// TestCloseHidesCredential verifies that the error of Close leaves out the password that
// the broker repeats. The disconnect does not reach the broker. The client then logs in
// again to end the session, which the broker refuses.
func TestCloseHidesCredential(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
			if received.Type() == packet.TypeConnect && broker.Conns()[0] != conn {
				conn.Send(&packet.ConnAck{
					ReasonCode: packet.NotAuthorized, Properties: &packet.Properties{ReasonString: "hunter2 has expired"},
				})

				return
			}

			conn.Accept(received)
		}

		var broken atomic.Bool

		service := newService(t, "mqtt://user:hunter2@broker.example.invalid/t?qos=1", func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := broker.Dial(ctx, network, address)

			return &breakableConn{Conn: conn, broken: &broken}, err
		}, t.Output())

		require.NoError(t, service.Send("message", nil))
		broken.Store(true)

		err := service.Close()
		require.ErrorContains(t, err, `Not authorized (0x87): "[redacted] has expired"`)
		assert.NotContains(t, err.Error(), "hunter2")
	})
}

// TestFailedCloseIsLogged verifies that a close that no caller waits for logs its
// failure. That is the close of an idle connection, and the close for a new
// configuration. With MQTT 3.1.1 the end of a session takes another connection, which
// the broker of the test does not accept.
func TestFailedCloseIsLogged(t *testing.T) {
	t.Parallel()

	// tests lists what closes the connection with the start of the warning.
	tests := []struct {
		end  func(t *testing.T, service *mqtt.Service)
		name string
		want string
	}{
		{
			name: "idle",
			end: func(*testing.T, *mqtt.Service) {
				// The disconnect gives up after 5 seconds.
				time.Sleep(idleTimeout + 6*time.Second)
			},
			want: `WARN disconnecting the idle connection failed error="`,
		},
		{
			name: "new configuration",
			end: func(t *testing.T, service *mqtt.Service) {
				t.Helper()

				serviceURL, err := url.Parse(brokerURL)
				require.NoError(t, err)
				require.NoError(t, service.Initialize(serviceURL, nil))
			},
			want: `WARN disconnecting the connection failed error="`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var (
					logs syncBuffer
					down atomic.Bool
				)

				broker := mqtttest.NewBroker(t)
				broker.Version = packet.V311
				service := newService(t, brokerURL+"?qos=1", func(ctx context.Context, network, address string) (net.Conn, error) {
					if down.Load() {
						return nil, errors.New("broker is down")
					}

					return broker.Dial(ctx, network, address)
				}, &logs)

				require.NoError(t, service.Send("message", nil))
				down.Store(true)
				tt.end(t, service)

				assert.Contains(t, logs.String(), tt.want)
			})
		})
	}
}

// TestInitializeClosesConnection verifies that a new configuration gets a new connection
// and a new client ID, and that the old connection ends in good order.
func TestInitializeClosesConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, broker.Dial, t.Output())

		require.NoError(t, service.Send("first", nil))

		serviceURL, err := url.Parse(brokerURL)
		require.NoError(t, err)
		require.NoError(t, service.Initialize(serviceURL, nil))
		require.NoError(t, service.Send("second", nil))

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Len(t, conns[0].Received[*packet.Disconnect](), 1)
		assert.Regexp(t, generatedClientID, conns[1].Received[*packet.Connect]()[0].ClientID)
		assert.NotEqual(t, conns[0].Received[*packet.Connect]()[0].ClientID, conns[1].Received[*packet.Connect]()[0].ClientID)
	})
}

// TestClientIDIsKept verifies that a service without a configured client ID uses the
// same one for each connection, and that another service has its own. Two services on
// one broker would otherwise end each other's connections.
func TestClientIDIsKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, broker.Dial, t.Output())

		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Close())
		require.NoError(t, service.Send("second", nil))
		require.NoError(t, newService(t, brokerURL, broker.Dial, t.Output()).Send("third", nil))

		conns := broker.Conns()
		require.Len(t, conns, 3)
		assert.Regexp(t, generatedClientID, conns[0].Received[*packet.Connect]()[0].ClientID)
		assert.Equal(t, conns[0].Received[*packet.Connect]()[0].ClientID, conns[1].Received[*packet.Connect]()[0].ClientID)
		assert.NotEqual(t, conns[0].Received[*packet.Connect]()[0].ClientID, conns[2].Received[*packet.Connect]()[0].ClientID)
	})
}

// TestSession verifies which session the broker is asked for, and what a close leaves
// behind.
//
// A session is of use to a message at QoS 1 or 2, and to a client that keeps it. Any
// other one ends with its connection. MQTT 3.1.1 can end a session only with a login
// that asks for a clean one. A session that is not kept takes another connection there.
func TestSession(t *testing.T) {
	t.Parallel()

	// login is what a client asks for when it connects.
	type login struct {
		version packet.Version
		expiry  uint32
		clean   bool
	}

	// tests lists service URLs with the logins and the Session Expiry Interval of the
	// last DISCONNECT, which is nil when it has none. A broker with MQTT 3.1.1 does not
	// count the login with MQTT 5 that it refuses first.
	tests := []struct {
		disconnectExpiry *uint32
		name             string
		query            string
		logins           []login
		version          packet.Version
	}{
		{name: "QoS 0", logins: []login{{version: packet.V5, clean: true}}, disconnectExpiry: new(uint32(0))},
		{name: "QoS 1", query: "?qos=1", logins: []login{{version: packet.V5, expiry: 60}}, disconnectExpiry: new(uint32(0))},
		{name: "kept", query: "?clientid=app&cleansession=no", logins: []login{{version: packet.V5, expiry: 60}}},
		{
			name:  "kept without a client ID",
			query: "?cleansession=no", logins: []login{{version: packet.V5, expiry: 60}}, disconnectExpiry: new(uint32(0)),
		},
		{
			name: "QoS 0 on 3.1.1", version: packet.V311,
			logins: []login{{version: packet.V311, clean: true}},
		},
		{
			name: "QoS 1 on 3.1.1", query: "?qos=1", version: packet.V311,
			logins: []login{{version: packet.V311}, {version: packet.V311, clean: true}},
		},
		{
			name: "kept on 3.1.1", query: "?clientid=app&cleansession=no", version: packet.V311,
			logins: []login{{version: packet.V311}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Version = tt.version
				service := newService(t, brokerURL+tt.query, broker.Dial, t.Output())

				require.NoError(t, service.Send("message", nil))
				require.NoError(t, service.Close())
				synctest.Wait()

				conns := broker.Conns()
				logins := make([]login, 0, len(conns))

				for _, conn := range conns {
					connect := conn.Received[*packet.Connect]()[0]

					var expiry uint32
					if connect.Properties != nil && connect.Properties.SessionExpiryInterval != nil {
						expiry = *connect.Properties.SessionExpiryInterval
					}

					logins = append(logins, login{version: connect.Version, expiry: expiry, clean: connect.CleanStart})
				}

				assert.Equal(t, tt.logins, logins)

				disconnects := conns[len(conns)-1].Received[*packet.Disconnect]()
				require.Len(t, disconnects, 1)

				var expiry *uint32
				if properties := disconnects[0].Properties; properties != nil {
					expiry = properties.SessionExpiryInterval
				}

				assert.Equal(t, tt.disconnectExpiry, expiry)
			})
		})
	}
}

// TestLostConnection verifies that a send at QoS 1 or 2 survives the loss of its
// connection. The client connects again and sends the message again, marked as a
// duplicate. The mark lets the broker recognize it.
func TestLostConnection(t *testing.T) {
	t.Parallel()

	for _, qos := range []string{"1", "2"} {
		t.Run("QoS "+qos, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Answer = dropFirst(packet.ConnAck{SessionPresent: true})
				service := newService(t, brokerURL+"?qos="+qos, broker.Dial, t.Output())

				require.NoError(t, service.Send("message", nil))

				conns := broker.Conns()
				require.Len(t, conns, 2)
				require.Equal(t, []string{"message"}, payloads(conns[1]))
				assert.False(t, conns[0].Received[*packet.Publish]()[0].Duplicate)
				assert.True(t, conns[1].Received[*packet.Publish]()[0].Duplicate)
			})
		})
	}
}

// TestLostConnectionAfterQoS0 verifies that a send at QoS 1 or 2 survives the loss of its
// connection when a send at QoS 0 has opened one before. That one has no session, so the
// later send closes it and opens another. A further send at QoS 0 then uses the new one.
func TestLostConnectionAfterQoS0(t *testing.T) {
	t.Parallel()

	// tests lists the QoS of the later send for each version of MQTT.
	tests := []struct {
		name    string
		version packet.Version
		qos     packet.QoS
	}{
		{name: "QoS 1 with MQTT 5", version: packet.V5, qos: packet.AtLeastOnce},
		{name: "QoS 2 with MQTT 5", version: packet.V5, qos: packet.ExactlyOnce},
		{name: "QoS 1 with MQTT 3.1.1", version: packet.V311, qos: packet.AtLeastOnce},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Version = tt.version
				broker.Answer = oneAtATime(t, broker, dropFirst(packet.ConnAck{SessionPresent: true}))
				service := newService(t, brokerURL, broker.Dial, t.Output())

				require.NoError(t, service.Send("first", nil))
				require.NoError(t, service.Send("second", &types.Params{"qos": strconv.Itoa(int(tt.qos))}))
				require.NoError(t, service.Send("third", nil))
				synctest.Wait()

				conns := broker.Conns()
				require.Len(t, conns, 3)
				assert.Equal(t, []string{"first"}, payloads(conns[0]))
				assert.Len(t, conns[0].Received[*packet.Disconnect](), 1)
				assert.Equal(t, []string{"second"}, payloads(conns[1]))
				require.Equal(t, []string{"second", "third"}, payloads(conns[2]))

				again := conns[2].Received[*packet.Publish]()[0]
				assert.Equal(t, tt.qos, again.QoS)
				assert.True(t, again.Duplicate)
			})
		})
	}
}

// TestLostConnectionLowersLimit verifies that a send fails when the connection is lost
// and the broker then accepts only smaller messages. The broker would end each
// connection on which the message arrives again.
func TestLostConnectionLowersLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		broker.Answer = dropFirst(packet.ConnAck{
			Properties: &packet.Properties{MaximumPacketSize: 20}, SessionPresent: true,
		})
		service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

		require.ErrorIs(t, service.Send("message", nil), mqtt.ErrMessageTooLarge)
		assert.Empty(t, broker.Conns()[1].Received[*packet.Publish]())
	})
}

// TestRefusedReconnect verifies that sends fail at once when the client cannot connect
// again after it has lost its connection, because the broker refuses the login or its
// certificate cannot be verified. The first send waits for that attempt. A send succeeds
// again as soon as the broker accepts the client.
func TestRefusedReconnect(t *testing.T) {
	t.Parallel()

	const (
		refused    = "broker refused the connection: Bad User Name or Password (0x86)"
		unverified = "tls: failed to verify certificate: x509: certificate signed by unknown authority"
	)

	certificate := &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}

	// tests lists the QoS with the end of the error. A new connection meets the error of
	// the dial, or a refused login without one.
	tests := []struct {
		dialErr error
		name    string
		qos     string
		wantErr string
	}{
		{name: "login at QoS 0", qos: "0", wantErr: refused},
		{name: "login at QoS 1", qos: "1", wantErr: refused},
		{name: "certificate at QoS 0", qos: "0", dialErr: certificate, wantErr: unverified},
		{name: "certificate at QoS 1", qos: "1", dialErr: certificate, wantErr: unverified},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var refusing atomic.Bool

				broker, refuser := mqtttest.NewBroker(t), mqtttest.NewBroker(t)
				refuser.Answer = answerLogin(&packet.ConnAck{ReasonCode: packet.BadUserNameOrPassword})
				service := newService(t, brokerURL+"?qos="+tt.qos, func(ctx context.Context, network, address string) (net.Conn, error) {
					switch {
					case !refusing.Load():
						return broker.Dial(ctx, network, address)
					case tt.dialErr != nil:
						return nil, tt.dialErr
					default:
						return refuser.Dial(ctx, network, address)
					}
				}, t.Output())

				require.NoError(t, service.Send("before", nil))
				refusing.Store(true)
				broker.Conns()[0].Close()
				synctest.Wait()

				start := time.Now()

				require.ErrorContains(t, service.Send("waiting", nil), tt.wantErr)
				assert.LessOrEqual(t, time.Since(start), time.Second)

				start = time.Now()

				require.ErrorContains(t, service.Send("during", nil), tt.wantErr)
				assert.Zero(t, time.Since(start))

				refusing.Store(false)

				require.NoError(t, service.Send("after", nil))
				synctest.Wait()

				conns := broker.Conns()
				require.Len(t, conns, 2)
				assert.Equal(t, []string{"after"}, payloads(conns[1]))
			})
		})
	}
}

// TestPassingRefusal verifies that the client connects again after a refusal that can
// pass. A busy broker can accept the next login. A broker that ends a connection because
// the client is not authorized has not refused a login, so the client can log in again.
func TestPassingRefusal(t *testing.T) {
	t.Parallel()

	// tests lists what ends the first connection, with the answer to each login.
	tests := []struct {
		end    func(conn *mqtttest.Conn)
		name   string
		logins []packet.ConnAck
	}{
		{
			name: "busy", end: (*mqtttest.Conn).Close,
			logins: []packet.ConnAck{{}, {ReasonCode: packet.ServerBusy}, {SessionPresent: true}},
		},
		{
			name:   "not authorized",
			end:    func(conn *mqtttest.Conn) { conn.Send(&packet.Disconnect{ReasonCode: packet.NotAuthorized}) },
			logins: []packet.ConnAck{{}, {SessionPresent: true}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				broker := mqtttest.NewBroker(t)
				broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
					conns := broker.Conns()

					switch {
					case received.Type() == packet.TypeConnect:
						conn.Send(&tt.logins[len(conns)-1])
					case received.Type() == packet.TypePublish && conn == conns[0]:
						tt.end(conn)
					default:
						conn.Accept(received)
					}
				}
				service := newService(t, brokerURL+"?qos=1", broker.Dial, t.Output())

				require.NoError(t, service.Send("message", nil))
				assert.Len(t, broker.Conns(), len(tt.logins))
			})
		})
	}
}

// TestExactlyOnceStartsSession verifies that a message at QoS 2 never goes into a session
// that an earlier program has left with an unfinished one, even with cleansession=no. Both
// can have the same number. The broker would then drop the new message and confirm it all
// the same.
func TestExactlyOnceStartsSession(t *testing.T) {
	t.Parallel()

	// The message that opens the later program's connection has each QoS in turn. Below
	// QoS 2 it goes on with the old session.
	for _, qos := range []string{"0", "1", "2"} {
		t.Run("after QoS "+qos, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				// unfinished reports that the broker has a session with a part of a message.
				// dropped reports that a message at QoS 2 has met that session.
				var unfinished, dropped atomic.Bool

				broker := mqtttest.NewBroker(t)
				broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
					switch received := received.(type) {
					case *packet.Connect:
						if received.CleanStart {
							unfinished.Store(false)
						}

						conn.Send(&packet.ConnAck{SessionPresent: unfinished.Load()})
					case *packet.Publish:
						if conn == broker.Conns()[0] {
							unfinished.Store(true)

							return
						}

						if received.QoS == packet.ExactlyOnce && unfinished.Load() {
							dropped.Store(true)
						}

						conn.Accept(received)
					default:
						conn.Accept(received)
					}
				}

				const query = "?clientid=app&cleansession=no&qos="

				earlier := newService(t, brokerURL+query+"2", broker.Dial, t.Output())
				require.ErrorIs(t, earlier.Send("unfinished", nil), context.DeadlineExceeded)
				require.NoError(t, earlier.Close())
				require.True(t, unfinished.Load())

				later := newService(t, brokerURL+query+qos, broker.Dial, t.Output())
				require.NoError(t, later.Send("opening", nil))
				assert.Equal(t, qos != "2", unfinished.Load())
				require.NoError(t, later.Send("message", &types.Params{"qos": "2"}))

				assert.False(t, dropped.Load())
			})
		})
	}
}

// TestExactlyOnceKeepsConnection verifies that a send at QoS 2 uses the connection of a
// send at QoS 1 when the broker had no session to go on with.
func TestExactlyOnceKeepsConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL+"?clientid=app&cleansession=no&qos=1", broker.Dial, t.Output())

		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Send("second", &types.Params{"qos": "2"}))

		conns := broker.Conns()
		require.Len(t, conns, 1)
		assert.Equal(t, []string{"first", "second"}, payloads(conns[0]))
	})
}

// TestTakenOverConnectionIsReplaced verifies that the client stops when another one
// takes over its client ID, and that the next send opens a new connection. Two clients
// that both connect again at once would go on ending each other's connections.
func TestTakenOverConnectionIsReplaced(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logs syncBuffer

		broker := mqtttest.NewBroker(t)
		broker.Answer = func(conn *mqtttest.Conn, received packet.Packet) {
			if publish, ok := received.(*packet.Publish); ok && string(publish.Payload) == "first" {
				conn.Send(&packet.Disconnect{ReasonCode: packet.SessionTakenOver})

				return
			}

			conn.Accept(received)
		}
		service := newService(t, brokerURL, broker.Dial, &logs)

		require.NoError(t, service.Send("first", nil))

		time.Sleep(idleTimeout / 2)
		require.Len(t, broker.Conns(), 1, "the client must not connect again by itself")

		require.NoError(t, service.Send("second", nil))
		synctest.Wait()

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Equal(t, []string{"second"}, payloads(conns[1]))
		assert.Contains(t, logs.String(), `WARN connection ended error="connection lost: broker ended the connection: Session taken over (0x8E)"`)
	})
}

// TestSendAfterLongOutage verifies that a send reaches a broker that is back after five
// minutes. The sends that fail meanwhile keep the connection from counting as idle.
func TestSendAfterLongOutage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var down atomic.Bool

		broker := mqtttest.NewBroker(t)
		service := newService(t, brokerURL, func(ctx context.Context, network, address string) (net.Conn, error) {
			if down.Load() {
				return nil, errors.New("broker is down")
			}

			return broker.Dial(ctx, network, address)
		}, t.Output())

		require.NoError(t, service.Send("before", nil))
		down.Store(true)
		broker.Conns()[0].Close()
		synctest.Wait()

		for start := time.Now(); time.Since(start) < 5*time.Minute; {
			require.Error(t, service.Send("during", nil))
			time.Sleep(idleTimeout / 2)
		}

		down.Store(false)

		require.NoError(t, service.Send("after", nil))
		synctest.Wait()

		conns := broker.Conns()
		require.Len(t, conns, 2)
		assert.Equal(t, []string{"after"}, payloads(conns[1]))
	})
}

// TestReconnectEndsWithClose verifies that a client that has lost its connection stops
// trying to connect once the service is closed. The close does not log in again to end
// the session, because the broker is likely still down.
func TestReconnectEndsWithClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var dials atomic.Int32

		broker := mqtttest.NewBroker(t)

		service := newService(t, brokerURL+"?qos=1", func(ctx context.Context, network, address string) (net.Conn, error) {
			if dials.Add(1) > 1 {
				return nil, errors.New("broker is down")
			}

			return broker.Dial(ctx, network, address)
		}, t.Output())

		require.NoError(t, service.Send("message", nil))
		broker.Conns()[0].Close()

		time.Sleep(10 * time.Second)

		before := dials.Load()
		require.Greater(t, before, int32(1), "the client must connect again by itself")

		start := time.Now()

		require.NoError(t, service.Close())
		assert.Zero(t, time.Since(start))

		time.Sleep(time.Hour)
		assert.Equal(t, before, dials.Load())
	})
}

// dropFirst returns an Answer function for a broker that loses the connection when the
// first message at QoS 1 or 2 arrives.
//
// Parameters:
//   - next: the answer to each login after that.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func dropFirst(next packet.ConnAck) func(conn *mqtttest.Conn, received packet.Packet) {
	var dropped atomic.Bool

	return func(conn *mqtttest.Conn, received packet.Packet) {
		switch received := received.(type) {
		case *packet.Connect:
			if dropped.Load() {
				conn.Send(&next)

				return
			}
		case *packet.Publish:
			if received.QoS != packet.AtMostOnce && dropped.CompareAndSwap(false, true) {
				conn.Close()

				return
			}
		default:
		}

		conn.Accept(received)
	}
}

// hold returns an Answer function for a broker that stops at the message "held" until a
// channel is closed.
//
// Parameters:
//   - held: the channel.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func hold(held <-chan struct{}) func(conn *mqtttest.Conn, received packet.Packet) {
	return func(conn *mqtttest.Conn, received packet.Packet) {
		if publish, ok := received.(*packet.Publish); ok && string(publish.Payload) == "held" {
			<-held
		}

		conn.Accept(received)
	}
}

// oneAtATime returns an Answer function for a broker that takes 100 milliseconds for each
// login. It fails the test when another connection is still open after that. A real broker
// ends that one, because both use the same client ID.
//
// Parameters:
//   - t: the test.
//   - broker: the broker.
//   - answer: the function that answers the packets.
//
// Returns:
//   - func(conn *mqtttest.Conn, received packet.Packet): the function.
func oneAtATime(
	t *testing.T, broker *mqtttest.Broker, answer func(conn *mqtttest.Conn, received packet.Packet),
) func(conn *mqtttest.Conn, received packet.Packet) {
	t.Helper()

	return func(conn *mqtttest.Conn, received packet.Packet) {
		if _, ok := received.(*packet.Connect); ok {
			time.Sleep(100 * time.Millisecond)

			for _, other := range broker.Conns() {
				if other == conn {
					continue
				}

				select {
				case <-other.Done():
				default:
					assert.Fail(t, "two connections with the same client ID are open")
				}
			}
		}

		answer(conn, received)
	}
}

// Write passes the data on, except for the one write after the connection has broken.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: the number of bytes that were written.
//   - error: [io.ErrClosedPipe] for the write that fails, or the error of the connection.
func (c *breakableConn) Write(data []byte) (int, error) {
	if c.broken.CompareAndSwap(true, false) {
		return 0, io.ErrClosedPipe
	}

	return c.Conn.Write(data)
}
