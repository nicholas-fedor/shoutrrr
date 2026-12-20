# Signalgrid

Upstream docs: <https://docs.signalgrid.co/api/push-api/>

## URL Format

{{< callout type="info" >}}
signalgrid://__`CLIENT_KEY`__@__`CHANNEL`__[?title=__`TITLE`__][&type=__`TYPE`__][&critical=Yes]
{{< /callout >}}

### URL Fields

* __ClientKey__ - Signalgrid client key (__Required__)
<br>URL part: User
* __Channel__ - Signalgrid channel token (__Required__)
<br>URL part: Host

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __critical__ - Deliver as a critical alert
  Default: ❌ `No`

* __title__ - Notification title
  Default: *empty*

* __type__ - Notification severity (CRIT, WARN, INFO, SUCCESS)
  Default: `INFO`
  Possible values: `INFO`, `WARN`, `SUCCESS`, `CRIT`


## Getting Started

1. Create a [Signalgrid account](https://web.signalgrid.co/)
2. Copy your [client key](https://docs.signalgrid.co/get-started/find-client-key/)
3. Copy a [channel token](https://docs.signalgrid.co/get-started/find-channel-token/)

```uri {filename="Basic notification"}
signalgrid://CLIENT_KEY@CHANNEL
```

## Parameters

- __`title`__: Optional notification title. Omitted from the API request when empty.
- __`type`__: Visual severity. One of `CRIT`, `WARN`, `INFO`, `SUCCESS` (default `INFO`). Lowercase values such as `info` are accepted.
- __`critical`__: When `Yes`/`true`, deliver as a [critical alert](https://docs.signalgrid.co/features/critical-notifications/) that can bypass Do Not Disturb on supported devices.

`type=CRIT` does **not** enable critical delivery. Set `critical=Yes` separately.

### Message level

A sender can set a message level with the `level` param, as `Params.SetLevel` does.
When neither the URL nor the send params set `type`, the level picks it:

| Level   | Type   |
|---------|--------|
| Debug   | `INFO` |
| Info    | `INFO` |
| Warning | `WARN` |
| Error   | `CRIT` |

A `type` in the URL or the send params takes precedence over the level, even when it is set to the default.
The level never enables critical delivery.

```uri {filename="Critical outage alert"}
signalgrid://CLIENT_KEY@CHANNEL?title=Server+Down&type=CRIT&critical=Yes
```

