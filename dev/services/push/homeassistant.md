# Home Assistant

Upstream docs: <https://developers.home-assistant.io/docs/api/rest/>

The Home Assistant service sends notifications through the REST API using a long-lived access token.
By default it creates a persistent notification in the Home Assistant frontend.
An optional `service` query parameter can target notify actions such as companion-app notifiers.

## URL Format

{{< callout type="info" >}}
homeassistant://__`LONG_LIVED_TOKEN`__@__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]
{{< /callout >}}

### URL Fields

* __Token__ - Long-lived access token (__Required__)
<br>URL part: User
* __Host__ - Home Assistant hostname (__Required__)
<br>URL part: Host
* __Port__ - Home Assistant port
  Default: *empty*
<br>URL part: Port
* __Path__ - Reverse-proxy path prefix
  Default: *empty*
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __disabletls__ - Disable TLS (use HTTP)
  Default: ❌ `No`

* __nid__ - Persistent notification ID
  Default: *empty*

* __service__ - Home Assistant action (domain.action or notify target)
  Default: *empty*

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __targets__ - Notify targets
  Default: *empty*

* __title__ - Notification title
  Default: *empty*


## Getting Started

1. Open your Home Assistant profile.
2. Create a __Long-Lived Access Token__.
3. Use the token as the URL username and your instance hostname as the host.

When the port is omitted, HTTPS uses port `443` and HTTP (`disabletls=yes`) uses port `8123`.

```uri {filename="HTTPS reverse proxy"}
homeassistant://LONG_LIVED_TOKEN@ha.example.com
```

```uri {filename="LAN HTTP"}
homeassistant://LONG_LIVED_TOKEN@homeassistant.local:8123/?disabletls=yes
```

`disabletls=yes` sends the long-lived Bearer token over HTTP. Use it only on a trusted, isolated network.

```uri {filename="Replace an existing persistent notification"}
homeassistant://LONG_LIVED_TOKEN@homeassistant.local:8123/?disabletls=yes&nid=watchtower&title=Update
```

`disabletls=yes` sends the long-lived Bearer token over HTTP. Use it only on a trusted, isolated network.

```uri {filename="Companion app notifier"}
homeassistant://LONG_LIVED_TOKEN@ha.example.com?service=notify.mobile_app_phone
```

## Parameters

- __`title`__: Optional notification title. Omitted from the request when empty.
- __`service`__: Home Assistant action. Empty defaults to `persistent_notification.create`. A value without a dot, such as `mobile_app_phone`, is sent as `notify/mobile_app_phone`. A value with a dot is sent as its domain and action, so `notify.mobile_app_phone` is sent as `notify/mobile_app_phone` too.
- __`targets`__: Comma-separated notify destinations. Sent as the Home Assistant `target` field and omitted for persistent notifications. Empty entries are dropped, and without any targets the field is omitted, so the selected action delivers to its own default recipients.
- __`nid`__: Persistent notification ID. When set, Home Assistant overwrites the notification with that ID. Omitted when empty.
- __`disabletls`__: Use HTTP instead of HTTPS.
- __`skiptlsverify`__: Skip TLS certificate verification. Use only with self-signed certificates.

Both TLS parameters work in the URL and in send params.
Shoutrrr logs a warning the first time a send skips certificate verification through its own client, and the first time a send goes out over HTTP.

The request is `POST /api/services/DOMAIN/ACTION` with `Authorization: Bearer LONG_LIVED_TOKEN` and a JSON body containing `message` plus any optional fields above.

Webhook triggers that fire automations are not part of this service. Those endpoints do not use a long-lived access token.

