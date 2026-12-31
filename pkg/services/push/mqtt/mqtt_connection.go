package mqtt

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/mqtt-client/packet"
	"golang.org/x/net/proxy"

	mqttclient "github.com/nicholas-fedor/mqtt-client"

	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// connection is an MQTT client with the sends that use it. The service's mutex guards
// the fields that track the sends in progress and the idle time.
type connection struct {
	// lastUsed is when the last send ended.
	lastUsed time.Time
	// client connects for the first send, and again after it has lost a connection.
	client *mqttclient.Client
	// idleTimer closes the connection when no send has used it for a while. It is nil
	// until the first send is done.
	idleTimer *time.Timer
	// logger is the logger of the service at the time the connection was made. A close
	// can run while the service gets another one.
	logger *slog.Logger
	// credential is what the login keeps secret, which a broker can repeat in its texts.
	// It is empty for a connection without a login.
	credential string
	// sends lets a close wait for the sends in progress.
	sends sync.WaitGroup
	// activeSends counts the sends in progress.
	activeSends int
	// opened reports that the client has connected at least once. From then on it connects
	// again on its own.
	opened atomic.Bool
	// adopted reports that the session can be one that the broker has from an earlier
	// client. It ends when the broker answers a login that it has none.
	adopted atomic.Bool
	// hasSession reports that the client can finish a message at QoS 1 or 2 after it has
	// lost the connection.
	hasSession bool
	// keepSession reports that the broker keeps the session after a close.
	keepSession bool
}

// Waits between two attempts to connect. The longest is well below the 10 seconds of a
// send, so that a send reaches a broker that is back after a long outage.
const (
	// firstRetryDelay is the longest wait after the first failure. It doubles with each
	// further one.
	firstRetryDelay = time.Second
	// maxRetryDelay is the longest wait after any failure.
	maxRetryDelay = 5 * time.Second
	// maxRetryDoublings is how many times the wait can double before it is too long.
	maxRetryDoublings = 3
)

// defaultDial returns the dial function of a service without a custom one.
//
// Returns:
//   - types.DialContextFunc: a function that connects through the proxy of the
//     all_proxy environment variable when it is set, and directly otherwise.
func defaultDial() types.DialContextFunc {
	if os.Getenv("all_proxy") != "" {
		return proxy.Dial
	}

	return new(net.Dialer).DialContext
}

// retryDelay returns the wait before the client tries to connect again. A random part
// keeps many clients from coming back at the same time.
//
// The client stops after a failure that another attempt does not repair, such as a refused
// login. A send that waits for the connection then fails with that reason, and the next
// send opens a new connection.
//
// Parameters:
//   - failures: the number of failures in a row, from 1.
//   - err: the last failure.
//
// Returns:
//   - time.Duration: the wait, which is between half a second and 5 seconds.
//   - bool: false when the client has to stop.
func retryDelay(failures int, err error) (time.Duration, bool) {
	longest := min(firstRetryDelay<<min(failures-1, maxRetryDoublings), maxRetryDelay)

	// #nosec G404 -- The random part is no secret.
	return longest - rand.N(longest/2), mqttclient.IsTemporary(err) //nolint:mnd // It is up to half of the time.
}

// close waits for the sends in progress and then disconnects from the broker, which
// takes at most 5 seconds.
//
// The broker discards the session too, unless the config keeps it. That takes another
// connection with MQTT 3.1.1, whose DISCONNECT cannot say it.
//
// Returns:
//   - error: the reason why the broker was not told, or nil. It is nil too when the
//     connection is lost.
func (c *connection) close() error {
	c.sends.Wait()

	ctx, stop := context.WithTimeout(context.Background(), disconnectTimeout)
	defer stop()

	end := c.client.Disconnect

	// Without a connection, ending the session would log in again.
	if _, connected := c.client.Connection(); connected && !c.keepSession {
		end = c.client.EndSession
	}

	return brokerError(end(ctx), c.credential)
}

// closeAndLog closes the connection and logs a failure, for a close whose result nobody
// gets.
//
// Parameters:
//   - failure: the message of the log record for a failure.
func (c *connection) closeAndLog(failure string) {
	if err := c.close(); err != nil {
		c.logger.LogAttrs(context.Background(), slog.LevelWarn, failure, slog.Any(logging.KeyError, err))
	}
}

// publish publishes message. It connects to the broker first when there is no connection.
//
// Parameters:
//   - ctx: cancellation and deadline for both.
//   - config: the configuration of the send, which has the topic, QoS and retain flag.
//   - message: the payload.
//
// Returns:
//   - byte: the broker's reason code, which is not 0 when it has a remark.
//   - error: a [PublishError] when the broker refuses the message, or an error wrapping
//     [ErrMessageTooLarge] when it is too large. Any other error wraps its cause.
func (c *connection) publish(ctx context.Context, config *Config, message string) (byte, error) {
	if err := c.client.Connect(ctx); err != nil {
		return 0, fmt.Errorf("connecting to MQTT broker: %w", brokerError(err, c.credential))
	}

	c.opened.Store(true)

	if c.adopted.Load() {
		if connected, ok := c.client.Connection(); ok && !connected.SessionPresent {
			c.adopted.Store(false)
		}
	}

	//nolint:exhaustruct_v5 // The other fields are optional properties of MQTT 5.
	result, err := c.client.Publish(ctx, mqttclient.Message{
		Topic:   config.Topic,
		Payload: []byte(message),
		QoS:     mqttclient.QoS(config.QoS), // #nosec G115 -- The config check keeps QoS between 0 and 2.
		Retain:  config.Retained,
	})
	if err == nil {
		return byte(result.Code), nil
	}

	refusal, refused := errors.AsType[*mqttclient.ReasonError](err)

	switch {
	case refused && (refusal.Packet == packet.TypePubAck || refusal.Packet == packet.TypePubRec):
		return 0, PublishError{
			ReasonCode:   byte(refusal.Code),
			ReasonString: redact.ServerText(refusal.Reason, nil, c.credential),
		}
	case errors.Is(err, mqttclient.ErrRequestTooLarge):
		err = fmt.Errorf("%w: %w", ErrMessageTooLarge, err)
	default:
		err = brokerError(err, c.credential)
	}

	return 0, fmt.Errorf("publishing to MQTT topic %q: %w", config.Topic, err)
}

// serves reports whether a send can use the connection. A client stops for good when
// another one takes over its client ID, or when it cannot connect again after a loss, such
// as after a refused login. A message at QoS 1 or 2 needs a session, which lets it survive
// the loss of the connection. A message at QoS 2 needs one that no earlier client
// has used.
//
// Parameters:
//   - config: the configuration of the send.
//
// Returns:
//   - bool: false when the send needs another connection.
func (c *connection) serves(config *Config) bool {
	switch {
	case c.client.Err() != nil:
		return false
	case config.QoS == QoSExactlyOnce:
		return c.hasSession && !c.adopted.Load()
	default:
		return c.hasSession || config.QoS == QoSAtMostOnce
	}
}
