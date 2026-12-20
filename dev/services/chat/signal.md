# Signal

## URL Format

{{< callout type="info" >}}
signal://[__`USER`__[:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/__`SOURCE_PHONE`__/__`RECIPIENT_1`__[/__`RECIPIENT_2`__/...]
{{< /callout >}}

A URL without a host, such as `signal:///+18005550100/+18005550101`, uses `localhost`, with port `8080` unless the URL sets one.

### URL Fields

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __recipients__ - Recipient phone numbers, group IDs, or u: usernames (__Required__)
  Aliases: `to`

* __source__ - Source phone number (with country code) (__Required__)

* __attachments__ - Comma-separated raw base64 attachments; a data: value is one URI
  Default: *empty*

* __disabletls__ - Disable TLS for Signal REST API connection
  Default: ❌ `No`

* __host__ - Signal REST API server hostname or IP
  Default: `localhost`

* __notifyself__ - Notify the sender's devices. When No, sends notify_self=false.
  Default: ✔ `Yes`

* __password__ - Password for HTTP Basic Auth
  Default: *empty*

* __port__ - Signal REST API server port
  Default: `8080`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __textmode__ - Message text mode (None omits text_mode; Styled enables markup)
  Default: `None`
  Aliases: `text_mode`
  Possible values: `None`, `Normal`, `Styled`

* __title__ - Optional title prepended to the message body
  Default: *empty*

* __token__ - API token for Bearer authentication
  Default: *empty*
  Aliases: `apikey`

* __user__ - Username for HTTP Basic Auth
  Default: *empty*


> [!NOTE] Authentication Priority
> If both token and user/password are provided, the API token takes precedence and uses Bearer authentication.
> This is useful for [secured-signal-api](https://github.com/codeshelldev/secured-signal-api) which prefers Bearer tokens.

## Setting up Signal API Server

Signal notifications require a Signal API server that can send messages on behalf of a registered Signal account. These implementations are built on top of __[signal-cli](https://github.com/AsamK/signal-cli)__, the unofficial command-line interface for Signal.

Popular open-source implementations include:

- __[signal-cli-rest-api](https://github.com/bbernhard/signal-cli-rest-api)__: Dockerized REST API wrapper for signal-cli
- __[secured-signal-api](https://github.com/codeshelldev/secured-signal-api)__: Security proxy for signal-cli-rest-api with authentication and access control

Common setup involves:

1. __Phone Number__: A dedicated phone number registered with Signal
2. __API Server__: A server running signal-cli with REST API capabilities
3. __Account Linking__: Linking the server as a secondary device to your Signal account
4. __Optional Security Layer__: Authentication and endpoint restrictions via a proxy

The server must be able to receive SMS verification codes during initial setup and maintain a persistent connection to Signal's servers.

> [!NOTE] Setup Resources
> See the [signal-cli-rest-api documentation](https://github.com/bbernhard/signal-cli-rest-api) and [secured-signal-api documentation](https://github.com/codeshelldev/secured-signal-api) for detailed setup instructions.

## Recipients

Recipients can be:

- __Phone numbers__: With country code (e.g., +18005550101)
- __Group IDs__: In the format `group.groupId`.
  A group ID can contain `/`, which you write as `%2F` so the group ID stays one path segment.
  The URLs Shoutrrr writes use this form.
  An unescaped `/` also works, and the group ID then spans several path segments up to the next phone number (`+...`), username (`u:...`), or group ID (`group....`).
  That form cannot carry a group ID with a `/` followed by `+`.
- __Usernames__: In the format `u:nickname.123`

Recipients set with the `recipients` (or `to`) query or send param are comma-separated and must use the same formats.

> [!IMPORTANT]
> The Signal API rejects mixed recipient types in a single `/v2/send` request.
> Shoutrrr splits them: all phone numbers go in one request, all usernames in another, and each group in its own request.
> A URL that lists phones and a group therefore results in more than one POST.
> If any of those requests fail, the others may already have been sent.

## TLS Configuration

- Use `signal://` for HTTPS (default, recommended)
- Use `signal://...?disabletls=yes` for HTTP (insecure, for local testing only)
- Use `skiptlsverify=yes` to skip certificate-chain trust and hostname validation (expired, untrusted, and hostname-mismatched certificates). TLS 1.2 remains the minimum.
- Both options also work as send params.
- Shoutrrr logs a warning the first time a send skips certificate verification through its own client, and the first time a send goes out over HTTP.

## Examples

### Send to a single phone number

```
signal://localhost:8080/+18005550100/+18005550101
```

### Send to multiple recipients

```
signal://localhost:8080/+18005550100/+18005550101/+18005550102/group.testgroup
```

The two phone numbers are sent together. The group is a second `/v2/send` call.

### Send to a group

```
signal://localhost:8080/+18005550100/group.abcdefghijklmnop=
```

### Send to a group ID that contains a slash

```
signal://localhost:8080/+18005550100/group.ABCD%2FEFGH=/+18005550101
```

The recipients are the group `group.ABCD/EFGH=` and the phone number `+18005550101`.
The unescaped form `group.ABCD/EFGH=` reads the same.

### With authentication

```
signal://USER:PASSWORD@localhost:8080/+18005550100/+18005550101
```

### With API token (Bearer auth)

```
signal://localhost:8080/+18005550100/+18005550101?token=API_TOKEN
```

### Send to a username

```
signal://localhost:8080/+18005550100/u:someuser.123
```

### Using HTTP instead of HTTPS

```
signal://localhost:8080/+18005550100/+18005550101?disabletls=yes
```

### Styled message

```
signal://localhost:8080/+18005550100/+18005550101?textmode=styled
```

> [!NOTE]
> - When `textmode=styled`, the message body may include `*italic*`, `**bold**`, `~strikethrough~`, `||spoiler||`, and `` `monospace` ``.
> - Escape a formatting character with two backslashes.
> - If `textmode` is omitted, the JSON `text_mode` field is omitted and the API server default applies.

### Title

Signal has no separate title field.
A non-empty `title` (URL query, or the send `title` param) is prepended as the first line of the message.
With `textmode=styled` the title is wrapped in `**...**`.

```
signal://localhost:8080/+18005550100/+18005550101?title=Alert&textmode=styled
```

## Attachments

Use the `attachments` query parameter or send param with comma-separated raw base64 values.
If the value contains `data:`, it is sent as a single data URI (data URIs contain commas, so they are not split).

```
signal://localhost:8080/+18005550100/+18005550101?attachments=BASE64_DATA_1,BASE64_DATA_2
```

> [!NOTE] Attachment Format
> Raw base64 entries may be comma-separated.
> A `data:` URI must be sent as a single value.

## Implementation Notes

Shoutrrr's Signal service sends messages using POST requests to the Signal API server's `/v2/send` endpoint.
Requests use HTTPS by default and HTTP only when TLS is disabled.
The JSON payload contains the message, source number, recipient list, and optional `text_mode`, `notify_self`, and `base64_attachments`.
The API server handles the actual Signal protocol communication.
A successful response lists the result of each send.
If it reports recipients that Signal could not reach, such as unregistered numbers, the send returns an error that names each recipient and the failure reason.

