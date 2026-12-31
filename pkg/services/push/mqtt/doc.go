// Package mqtt provides a notification service for sending messages to MQTT brokers.
//
// MQTT (Message Queuing Telemetry Transport) is a lightweight messaging protocol
// ideal for small sensors and mobile devices, optimized for high-latency or
// unreliable networks. This service supports both standard (mqtt://) and secure
// (mqtts://) connections. It speaks MQTT 5. It uses MQTT 3.1.1 with a broker that
// refuses MQTT 5.
//
// # URL Format
//
// The service URL follows the format:
//
//	mqtt://[username[:password]@]host[:port]/topic[?options]
//	mqtts://[username[:password]@]host[:port]/topic[?options]
//
// Where:
//   - username: optional username for authentication
//   - password: optional password for authentication
//   - host: MQTT broker hostname (default: localhost)
//   - port: optional port number (default: 1883 for mqtt://, 8883 for mqtts://,
//     80 and 443 over WebSocket)
//   - topic: target topic name (required)
//   - options: configuration parameters
//
// # Configuration Options
//
// The following query parameters can be used to configure the service:
//
//   - clientid: MQTT client identifier (default: shoutrrr and 12 random
//     characters, chosen per service)
//   - qos: Quality of Service level (0=at most once, 1=at least once, 2=exactly once)
//   - retained: retain message on broker (default: no)
//   - cleansession: start with a clean session (default: yes)
//   - disabletls: connect without TLS (default: yes for mqtt://, no for
//     mqtts://). It overrides the scheme.
//   - skiptlsverify: skip TLS certificate verification (default: no). The
//     deprecated disabletlsverification key sets it too.
//   - websocketpath: connect over WebSocket at this path, such as /mqtt
//
// # Quality of Service (QoS) Levels
//
// MQTT supports three QoS levels:
//   - 0 (At most once): Message delivered at most once, no acknowledgment
//   - 1 (At least once): Message delivered at least once, requires acknowledgment
//   - 2 (Exactly once): Message delivered exactly once, requires four-part handshake
//
// # Usage Examples
//
// ## Basic notification
//
//	url := "mqtt://broker.example.com/notifications"
//	err := shoutrrr.Send(url, "Hello from Shoutrrr!")
//
// ## Notification with authentication
//
//	url := "mqtt://user:password@broker.example.com/sensors/temperature"
//	err := shoutrrr.Send(url, "Temperature: 25°C")
//
// ## Secure connection with QoS
//
//	url := "mqtts://broker.example.com/alerts?qos=1&retained=yes"
//	err := shoutrrr.Send(url, "System alert: High CPU usage")
//
// ## Custom client ID and clean session
//
//	url := "mqtt://broker.example.com/events?clientid=myapp&cleansession=no"
//	err := shoutrrr.Send(url, "Event triggered")
//
// # Common Use Cases
//
// ## IoT Device Notifications
//
// Send notifications from IoT devices to central systems:
//
//	url := "mqtt://iot-broker.local/sensors/living-room?retained=yes"
//	err := shoutrrr.Send(url, "Motion detected")
//
// ## Home Automation
//
// Integrate with home automation systems like Home Assistant:
//
//	url := "mqtt://homeassistant.local/homeassistant/sensor/temperature"
//	err := shoutrrr.Send(url, `{"state": "22.5", "unit": "°C"}`)
//
// ## Real-time Monitoring
//
// Send monitoring alerts to MQTT topics:
//
//	url := "mqtts://mqtt.example.com/monitoring/alerts?qos=1"
//	err := shoutrrr.Send(url, "Server CPU usage above 90%")
//
// # TLS Configuration
//
// For secure connections, use the mqtts:// scheme (TLS enabled by default):
//
//	url := "mqtts://broker.example.com:8883/secure-topic"
//
// The mqtt:// scheme connects without TLS. The disabletls key overrides the
// scheme in either direction, so this URL connects without TLS:
//
//	url := "mqtts://broker.example.com:8883/secure-topic?disabletls=true"
//
// A [Config] built in code uses TLS unless [Config.DisableTLS] is set, and
// connects to port 8883 when its port is 0, or to port 443 over WebSocket.
//
// To skip TLS certificate verification (useful for testing with self-signed certs):
//
//	url := "mqtts://broker.example.com/topic?skiptlsverify=yes"
//
// The first connection without TLS, or without certificate verification,
// logs a warning.
//
// # WebSocket
//
// The websocketpath key connects over WebSocket. Its value is the path of the
// broker's WebSocket listener. The path of the service URL remains the topic:
//
//	url := "mqtts://broker.example.com:8084/alerts?websocketpath=/mqtt"
//
// Such a connection starts as an HTTP request. It uses the proxy of the
// HTTP_PROXY and HTTPS_PROXY environment variables.
//
// # Connection Behavior
//
// The first Send opens a connection to the broker, and later sends reuse it.
// A send at QoS 1 or 2 replaces a connection that a send at QoS 0 has opened with
// a clean session, because a message on that one would not survive the loss of the
// connection.
// A send at QoS 2 always uses a session that is new to the broker, even with
// cleansession=no. The broker could otherwise take the message for an unfinished one of an
// earlier program and drop it.
// A connection that no send has used for 60 seconds is closed, and the next Send
// reconnects. Call Close to disconnect when the service is no longer needed.
// SendContext bounds the wait for the connection and the publish by its
// context, or by the 10 second send budget when the context has no deadline.
// The connection itself outlives the send.
//
// A send fails at once when the broker refuses the login or its certificate cannot be
// verified. It tries again until its time runs out when the broker cannot be reached.
// After a lost connection the service reconnects by itself. It then sends a message at
// QoS 1 or 2 again that the broker has not confirmed.
// The same failures end these attempts. A send that waits for the connection fails with
// that reason, and the next one opens a new connection.
//
// An MQTT 5 broker may announce the largest packet it accepts when the connection
// opens. A message that would make a larger packet fails with
// [ErrMessageTooLarge] before it is sent.
package mqtt
