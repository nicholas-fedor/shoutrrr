# MQTT

MQTT is a lightweight messaging protocol for small sensors and mobile devices, ideal for IoT and low-bandwidth environments. Upstream docs: <https://mqtt.org/>

## Features

- __QoS Levels__: Support for Quality of Service levels 0 (at most once), 1 (at least once), and 2 (exactly once)
- __Retained Messages__: Messages can be retained by the broker for new subscribers
- __TLS/SSL Support__: Secure connections via the `mqtts://` scheme
- __WebSocket Support__: Connections to brokers that are reached over WebSocket
- __Authentication__: Username and password, username only, or password only (such as an access token)
- __Clean Session__: Control whether the broker maintains session state
- __Managed Connection__: The first send connects to the broker, later sends reuse the connection, and an idle connection is closed after 60 seconds

## Getting Started

MQTT is widely used in IoT, home automation, and real-time messaging applications.
The protocol is supported by many popular brokers:

- __Mosquitto__: A popular open-source MQTT broker
- __Home Assistant__: Built-in MQTT support for smart home automation
- __EMQX__: Enterprise-grade MQTT broker
- __HiveMQ__: Scalable MQTT platform

> [!NOTE] MQTT Versions
> Shoutrrr connects with MQTT 5.
> When the broker refuses that version, Shoutrrr connects with MQTT 3.1.1, which has these limits:
>
> - A password needs a username.
> - The broker does not tell Shoutrrr that it refused a message.
> - The broker does not announce how large a message can be.
> - The broker keeps a session without a time limit.

To send notifications via MQTT, you need a running MQTT broker and a topic to publish to.
Topics use a hierarchical naming scheme with forward slashes (e.g., `home/alerts`, `sensors/temperature`).
A URL without a host, such as `mqtt:///home/alerts`, connects to a broker on `localhost`.
The topic is the URL path after its first slash, so a topic that starts with a slash, such as `/home/alerts`, which MQTT treats as distinct from `home/alerts`, is written with two: `mqtt://broker.example.com//home/alerts`.
A topic name cannot contain the `+` or `#` wildcards, which MQTT only allows in subscriptions, so a URL with one in its topic is rejected.
That includes a trailing `#`, such as `mqtt://broker.example.com/home/#`, which a URL reads as an empty fragment rather than part of the topic.

## URL Formats

The MQTT service supports two URL schemes for connection security:

- __`mqtt://`__: Standard unencrypted connection (port 1883 by default)

{{< url-format >}}
mqtt://[[__`USERNAME`__][:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/__`TOPIC`__
{{< /url-format >}}

- __`mqtts://`__: TLS-encrypted connection (port 8883 by default)

{{< url-format >}}
mqtts://[[__`USERNAME`__][:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/__`TOPIC`__
{{< /url-format >}}

### WebSocket

Set `websocketpath` to connect over WebSocket, which helps when a firewall or a reverse proxy only lets web traffic through to the broker.
Its value is the path of the broker's WebSocket listener, which is `/mqtt` on many brokers.
The path in the URL itself remains the topic.

{{< url-format >}}
mqtts://__`HOST`__[:__`PORT`__]/__`TOPIC`__?websocketpath=/mqtt
{{< /url-format >}}

The `mqtts://` scheme then connects with TLS (`wss`) and `mqtt://` without it (`ws`).
A URL without a port uses 443 with TLS and 80 without it.
Many brokers listen on other ports, such as 8084 and 8083 for EMQX, so check the broker's configuration.

The connection starts as an HTTP request.
It uses the proxy in the `HTTPS_PROXY` or `HTTP_PROXY` environment variable, as described in the [proxy guide](../../../guides/proxy/).
An HTTP proxy has to allow a tunnel to the broker's port.

The [playground](../../../playground/) can also send to such a broker.
There the browser checks the certificate, so `skiptlsverify` has no effect.

### URL Fields

* __Username__ - Auth username
  Default: *empty*
<br>URL part: User
* __Password__ - Auth password
  Default: *empty*
<br>URL part: Password
* __Host__ - MQTT broker hostname
  Default: `localhost`
<br>URL part: Host
* __Port__ - MQTT broker port (default 8883 with TLS and 1883 without, 443 and 80 over WebSocket)
  Default: *empty*
<br>URL part: Port
* __Topic__ - Target topic name (__Required__)
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __cleansession__ - Start with a clean session
  Default: ✔ `yes`

* __clientid__ - MQTT client identifier (default: shoutrrr and 12 random characters, chosen per service)
  Default: *empty*

* __disabletls__ - Disable TLS encryption
  Default: ❌ `no`

* __qos__ - Quality of Service level (0, 1, or 2)
  Default: `0`
  Possible values: `AtMostOnce`, `AtLeastOnce`, `ExactlyOnce`

* __retained__ - Retain message on broker
  Default: ❌ `no`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `no`
  Deprecated: `disabletlsverification`

* __websocketpath__ - Connect over WebSocket at this path, such as /mqtt
  Default: *empty*


> [!WARNING] TLS Configuration Options
> The following options control TLS behavior:
>
> - __`disabletls`__: When set to `yes`, forces an **unencrypted connection** even if the `mqtts://` scheme is used.
>   When set to `no`, connects with TLS even if the `mqtt://` scheme is used.
>   Either way, the key overrides the scheme and selects the default port that belongs to it.
>
> - __`skiptlsverify`__: When set to `yes`, skips TLS certificate verification while still using encryption. This is useful for self-signed certificates.
>
> Shoutrrr logs a warning the first time it connects without TLS or without verifying the certificate.
>
> In Go, `Config.DisableTLS` alone decides whether the connection uses TLS.
> A `Config` built in code uses TLS unless `DisableTLS` is set.
> It connects to port 8883 when `Port` is 0, or to port 443 when `WebSocketPath` is set.
> `GetURL` writes the `mqtts://` scheme for a config that uses TLS and `mqtt://` for one that does not.

> [!CAUTION] Security Warning: Silent TLS Downgrade
> Setting __`disabletls=yes`__ with `mqtts://` will force an unencrypted connection despite the secure scheme. This is **likely unexpected behavior** and can cause silent downgrades where you believe traffic is encrypted but it is not.
>
> **Recommendation**: If you intentionally want an unencrypted connection, use `mqtt://` (non-TLS scheme) instead of combining `mqtts://` with `disabletls=yes`.

> [!WARNING] Deprecated
> The `disabletlsverification` parameter is deprecated in favor of `skiptlsverify`.
> It still works and logs a warning the first time it is used, and `skiptlsverify` takes precedence when both are set. In Go, the `Config.DisableTLSVerification` field is likewise deprecated in favor of `Config.SkipTLSVerify`.

> [!TIP] When to Use `disabletls=yes`
> This option is intended for specific edge cases, such as:
>
> - **TLS-terminating proxy**: When connecting through a proxy that handles TLS termination, where the connection from client-to-proxy uses TLS but proxy-to-broker is plain MQTT. For example, a reverse proxy like Traefik or nginx that terminates TLS and forwards to an internal MQTT broker.
> - **Testing environments**: Local development where encryption is not required.

## Connection Lifecycle

The service connects to the broker lazily and keeps the connection open between sends.

### How It Works

1. `Initialize()` parses the URL and stores the configuration. It does not connect to the broker.
2. The first `Send()` opens the connection, and later sends reuse it.
3. A connection that has not been used for 60 seconds is closed. The next `Send()` opens a new one, so short-lived programs do not leave connections behind.
4. `Close()` disconnects from the broker. A later `Send()` reconnects. One that starts during the close waits for it first.

### Error Behavior

A send fails at once when the broker refuses the login or when its certificate cannot be verified.
The error has the reason that the broker gives.
Over WebSocket, a send also fails at once when the server does not offer MQTT at the path.

When the broker cannot be reached or is too busy, the send tries again until its time runs out.
Shoutrrr logs the reason of each failed attempt that another one follows.

The next `Send()` tries again after any error, without a new call to `Initialize()`.

Shoutrrr reconnects by itself when it loses an open connection.
It waits at most 5 seconds between two attempts.
It then sends a message at QoS 1 or 2 again if the broker has not confirmed it.
Such a message can still arrive after its send has run out of time and failed.

An error that makes a first send fail at once also ends these attempts.
A send that waits for the connection then fails with that error.

A broker can repeat the password in its reasons.
Shoutrrr removes it from errors and logs.
Without a password, it removes the username, because some brokers expect an access token there.

### Message Size

A broker with MQTT 5 may announce the largest packet it accepts when the connection opens.
A send whose message would make a larger packet fails with `ErrMessageTooLarge` before anything is sent, since the broker would disconnect the client instead of delivering the message.
The packet also holds the topic and a few header bytes, so the largest message is a little smaller than the broker's limit.
A broker that announces no limit accepts packets up to about 256 MB, the largest MQTT can encode.
A lower limit after a reconnect also applies to a message that has to be sent again.

### Client ID

The broker keeps one session per client ID.
When a client connects with an ID that another connected client uses, the broker disconnects the other one.
Shoutrrr does not reconnect by itself in that case.
The next `Send()` opens a new connection.

Without a `clientid`, each service uses its own ID, such as `shoutrrrK4QZ7M2XWB5D`.
It is `shoutrrr` followed by 12 random letters and digits.
The service keeps it for every connection it opens, and `Initialize()` chooses a new one.

Set `clientid` in these cases:

- The broker accepts only known client IDs.
- A session should outlast its connection, with `cleansession=no`.

Give each program that connects at the same time its own `clientid`.

A session lets Shoutrrr finish a message at QoS 1 or 2 after it has lost the connection.
The broker keeps it as follows.

| `cleansession` | Shoutrrr closes the connection | The connection is lost |
| --- | --- | --- |
| `yes` (default) at QoS 0 | The broker discards the session | The broker discards the session |
| `yes` (default) at QoS 1 or 2 | The broker discards the session | The broker keeps the session for 60 seconds |
| `no` with a `clientid` | The broker keeps the session for 60 seconds | The broker keeps the session for 60 seconds |
| `no` without a `clientid` | The broker discards the session, since no later program can resume it | The broker keeps the session for 60 seconds |

The QoS is that of the send that opens the connection.
A send at QoS 1 or 2 replaces a connection that a send at QoS 0 has opened with `cleansession=yes`, so that it gets a session.
A send at QoS 2 also replaces a connection that continues an earlier session.
The new connection waits until the sends in progress on the old one are done.

Shoutrrr asks for the 60 seconds.
The broker may choose a different interval.
MQTT 3.1.1 has no such interval.
A broker with that version keeps the session until a client with the same ID discards it.

With `cleansession=no`, Shoutrrr continues the session that the broker has at QoS 0 or 1.
At QoS 2 it always starts a new one.
The broker could otherwise take a message for an earlier one that it has not finished, and drop it.

### Send Params

Params apply to a single send and do not change the service configuration. The `qos` and `retained` params affect every send that uses them. The connection params (`clientid`, `cleansession`, `disabletls`, `skiptlsverify`, and `websocketpath`) apply when that send opens the connection, and are ignored while an existing connection is reused.
A send with `qos=1` or `qos=2` can still open a new connection, as described under [Client ID](#client-id).
When the URL names no port, `disabletls` and `websocketpath` also select the default port that belongs to them.

```go {filename="Example Send Params"}
// Publish this message as retained with QoS 1, without changing later sends
params := types.Params{
    "qos":      "1",
    "retained": "yes",
}
service.Send(message, &params)
```

## Examples

```uri {filename="Basic Notification"}
mqtt://broker.example.com/notifications
```

```uri {filename="With Authentication"}
mqtt://USERNAME:PASSWORD@broker.example.com:1883/home/alerts
```

```uri {filename="Secure Connection"}
mqtts://USERNAME:PASSWORD@broker.example.com:8883/home/alerts
```

```uri {filename="With QoS and Retained Message"}
mqtt://broker.example.com/alerts?qos=1&retained=yes
```

```uri {filename="Home Assistant"}
mqtt://homeassistant.local:1883/homeassistant/notification
```

```uri {filename="Mosquitto broker with custom client ID"}
mqtt://mosquitto.example.com:1883/sensors/alerts?clientid=shoutrrr-alerts&qos=2
```

```uri {filename="Self-signed Certificate"}
mqtts://broker.example.com:8883/secure/alerts?skiptlsverify=yes
```

```uri {filename="EMQX over WebSocket"}
mqtts://USERNAME:PASSWORD@broker.example.com:8084/home/alerts?websocketpath=/mqtt
```

```uri {filename="Full Configuration"}
mqtts://USERNAME:PASSWORD@mqtt.example.com:8883/production/alerts?clientid=prod-shoutrrr&qos=1&retained=yes&cleansession=no
```

