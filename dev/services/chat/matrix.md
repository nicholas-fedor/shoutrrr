# Matrix

Matrix is an open protocol for real-time communication. It is designed to allow users with accounts at one communications service provider to communicate with users of a different service provider via online chat. Upstream docs: <https://matrix.org/>

## Features

- __Matrix API v3 Compliance__: Implements the Matrix Client-Server API v3 specification
- __Token-based Authentication__: Use pre-generated access tokens or password-based login
- __Room Management__: Send messages to specific rooms or all joined rooms
- __Formatted Messages__: Send HTML or Markdown messages, with their plain text beside them
- __Auto-Join__: Automatically accepts room invites when rooms are explicitly specified in the configuration
- __TLS Support__: Secure connections, with options to disable TLS or skip certificate verification
- __Idempotent Sending__: Uses transaction IDs to prevent duplicate messages

## URL Format

{{< callout type="info" >}}
matrix://[__`USER`__]:__`PASSWORD`__@__`HOST`__[:__`PORT`__]/[?rooms=__`ROOM_1`__[,__`ROOM_2`__]][&format=__`FORMAT`__][&disabletls=yes][&skiptlsverify=yes]
{{< /callout >}}

If the port is omitted, the default port 443 (HTTPS) is used.

### URL Fields

* __User__ - Username or empty when using access token
  Default: *empty*
<br>URL part: User
* __Password__ - Password or access token (__Required__)
<br>URL part: Password
* __Host__ (__Required__)
<br>URL part: Host

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __disabletls__ - Connect over HTTP instead of HTTPS
  Default: ❌ `No`

* __format__ - Format the message is written in
  Default: `Text`
  Possible values: `Text`, `HTML`, `Markdown`

* __rooms__ - Room aliases, or with ! prefix, room IDs
  Default: *empty*
  Aliases: `room`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __title__ - Notification title, optionally set by the sender
  Default: *empty*


## Authentication

The Matrix service supports two authentication methods:

### Token-based Login (Default)

If no `USER` is specified, the `PASSWORD` is treated as an authentication token.
This allows you to use a pre-generated access token from your Matrix server, which is useful for CI/CD pipelines or when you don't want to store your password.
Simply omit `USER` and provide your access token as `PASSWORD`.
When the homeserver rejects that token, the send fails, since there is no password to log in with.

On a homeserver that uses [Matrix Authentication Service](https://element-hq.github.io/matrix-authentication-service/reference/cli/manage.html), an admin can issue an access token that does not expire.
Run `mas-cli manage issue-compatibility-token USERNAME`, where `USERNAME` is the account's user name.
On another homeserver, ask its admin how to get an access token for the account.

### Password Login

If a `USER` and `PASSWORD` are both supplied, the service will attempt to authenticate using the `m.login.password` flow.

Some homeservers offer no password login, such as one that signs users in only through single sign-on.
A send with a password then fails with an error that says so.
Use [token-based login](#token-based-login-default) with such a homeserver.

#### Login Sessions

The first send logs in.
Later sends reuse that login while the homeserver, user, and password stay the same.
When code changes the service's config to another homeserver or account, the next send logs in again.
An access token therefore only goes to the homeserver that issued it.

Each login names the same device, derived from the user and homeserver.
Repeated logins therefore do not add devices to the account.

#### Rejected Tokens

The homeserver rejects a stored access token as unknown in these cases:

- The token expired.
- An admin revoked the token.
- Another login to the same device replaced the token.

The send then handles the rejection as follows.

| Situation | What the send does |
| --- | --- |
| The stored token is rejected | Logs in again once and sends the request again with the new token |
| That login fails | Fails its later rooms with the login's error, without sending them |
| That login runs out of its room's share of the send's time | Logs in again for the next room |

> [!WARNING] Sharing an Account
> The Matrix spec has a login to an existing device revoke the device's earlier tokens, and homeservers such as Dendrite and conduwuit do so.
> Two programs that log in to one account on such a homeserver then take turns logging in again, which costs a login each time.
> Give each program its own account, or use an access token, to avoid that.

## Matrix API v3 Compliance

The Matrix service implements the Matrix Client-Server API v3 specification.
All API calls use v3 endpoints:

```text
/_matrix/client/v3/...
```

### HTTP Method

Messages are sent using the __PUT__ method to `/_matrix/client/v3/rooms/{roomId}/send/m.room.message/{txnId}`. This follows the v3 specification for idempotent message sending, ensuring that retrying a request due to network issues won't result in duplicate messages.

### Transaction IDs

The service automatically generates and includes a transaction ID (`txnId`) with each message send request.

This provides:

- __Deduplication__: If a request is retried, the server recognizes the same transaction ID and doesn't create duplicate messages
- __Reliability__: Safe to retry failed requests without worrying about message duplication

### Rate Limits

A homeserver that rate-limits a request answers with a 429 status and says how long to wait.
Shoutrrr waits that long and sends the request again, up to three times.
It reads the wait from the `Retry-After` header, in seconds or as a date, and falls back to the deprecated `retry_after_ms` field of the error body.
A wait that would end after the send's deadline fails the request at once.
Waits count toward the send's time budget, and each room keeps its share of it.
A message send keeps its transaction ID, so a retry cannot post the message twice.

### Authorization Header

The service passes the access token via the `Authorization: Bearer <token>` HTTP header, which is the recommended method per the v3 specification.

> [!NOTE] Matrix v3 Compliance
> As of Matrix Client-Server API v1.11, passing the access token via query parameter is deprecated. The service now exclusively uses the `Authorization: Bearer` header for all API requests. This ensures compliance with the latest specification and compatibility with Matrix Authentication Service (MAS).

```bash {filename="Authorization Header"}
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

## Title Parameter

The Matrix service now supports the `title` parameter. When provided, the title is prepended to the message body.

```bash {filename="With Title"}
shoutrrr send --title "Notification Title" --message "This is the message body" --url "matrix://USER:PASSWORD@matrix.example.com"
```

Output in Matrix:

```text
Notification Title

This is the message body
```

## Formatted Messages

Matrix messages are plain text unless they carry a formatted body.
The `format` key says what the message is written in:

| Value | The message is |
| --- | --- |
| `text` (default) | Plain text, sent as written. |
| `html` | HTML. |
| `markdown` | Markdown, rendered to HTML. |

The key is also a send param, so a sender can choose the format for each message.

An HTML or Markdown message goes out twice in one event:

| Event field | Content |
| --- | --- |
| `formatted_body` | The HTML: the message as written, or the HTML its Markdown renders to. `format` is set to `org.matrix.custom.html`. |
| `body` | The text of the HTML. |

Clients that render HTML show the formatted body.
Other clients show the plain body, and so do most push notifications.

In the plain body, each paragraph and list item takes a line of its own.
A link is followed by its target in parentheses.
A message without a title and with no tags but paragraphs and line breaks, such as Markdown without any syntax, needs no formatted body and goes out as plain text.

Shoutrrr fits rendered Markdown to what Matrix clients show:

- A link whose target is not an absolute `https`, `http`, `ftp`, `mailto`, or `magnet` URL becomes its text, since clients drop other targets.
- An image whose source is not an `mxc://` URL becomes a link to its source, since clients show images only from Matrix content.
- A link inside a link, such as an autolink in a link's text, becomes its text, since HTML does not allow one link inside another.
- An image inside a link, or one whose source cannot be a link, such as a data image, becomes its alt text.
- Markdown whose tags would nest more than 100 levels deep goes out as plain text, as the specification allows no deeper nesting. The plain text keeps the link targets of its images.

Markdown follows [CommonMark](https://commonmark.org/), with three differences:

- A single line break stays a line break.
- HTML written in the Markdown is shown as text.
- A link or image whose target uses the `javascript`, `vbscript`, `file`, or `data` scheme loses its target. A target that starts `data:image/png;`, `gif;`, `jpeg;`, or `webp;` is kept.

A title becomes a heading (`<h1>`) in the formatted body and a line of its own in the plain body.
Characters in the title that HTML reads as markup are escaped.

```bash {filename="HTML Message"}
shoutrrr send \
  --url 'matrix://:ACCESS_TOKEN@matrix.example.com/?rooms=!ROOM_ID:example.com&format=html' \
  --title 'Backup' \
  --message '<p>The nightly run <b>finished</b>. See <a href="https://example.com/runs/42">the report</a>.</p>'
```

Plain body:

```text
Backup

The nightly run finished. See the report (https://example.com/runs/42).
```

```bash {filename="Markdown Message"}
shoutrrr send \
  --url 'matrix://:ACCESS_TOKEN@matrix.example.com/?rooms=!ROOM_ID:example.com&format=markdown' \
  --title 'Backup' \
  --message 'The nightly run **finished**. See [the report](https://example.com/runs/42).'
```

Formatted body:

```html
<h1>Backup</h1><p>The nightly run <strong>finished</strong>. See <a href="https://example.com/runs/42">the report</a>.</p>
```

Plain body:

```text
Backup

The nightly run finished. See the report (https://example.com/runs/42).
```

> [!NOTE]
> The Matrix specification lists the [tags and attributes](https://spec.matrix.org/latest/client-server-api/#mroommessage-msgtypes) a message may use.
> A client leaves out anything else.
> The specification asks senders to keep to the same list.
> Shoutrrr sends an HTML message as written.
> Escape any text from another source before placing it in the HTML.
> The list allows a link only to an absolute `https`, `http`, `ftp`, `mailto`, or `magnet` URL, and an image only when its source is an `mxc://` URL.
> Tags may nest at most 100 levels deep.
> Shoutrrr fits Markdown messages to these rules, but not HTML messages.

## Rooms

If `rooms` are *not* specified, the service will send the message to all the rooms that the user has currently joined.
When the user has joined no room, the send fails.

Otherwise, the service will only send the message to the specified rooms.
Each send joins every listed room before its message, whether the room is given by alias or by room ID.
So if the user has been invited to a listed room, the send accepts that invite.
Joining a room the user has already joined changes nothing.

> [!WARNING] Room Joining
> The service will __not__ join any rooms unless they are explicitly specified in `rooms`.
> If you need the user to join those rooms, you can send a notification with `rooms` explicitly set once.

### Room Lookup

Rooms specified in `rooms` will be treated as room IDs if they start with a `!`.
If they have no such prefix (or use a *correctly escaped* `#`) they will instead be treated as aliases, and joining an alias gives its room ID.

__Auto-prepending__: For convenience, rooms that don't start with `#` or `!` will automatically have `#` prepended.
This applies to rooms from the URL and from send params alike.
For example, `rooms=general` becomes `rooms=#general`.
This allows you to use simple channel names without worrying about the prefix.
Spaces around each room are removed.

You can use either `rooms` (for multiple rooms) or `room` (for a single room) - both parameters work identically.

> [!NOTE] URL Encoding
> Don't use unescaped `#` for the channel aliases as that will be treated as the `fragment` part of the URL.
> Either omit them or URL encode them, i.e. `rooms=%23alias:server` or `rooms=alias:server`

## TLS

If you do not have TLS enabled on the server you can disable it by providing `disabletls=yes`.
This will effectively use `http` instead of `https` for the API calls.
A `disabletls` send param applies to that send only, including a login the send makes.
The first send without TLS logs a warning.

> [!WARNING] Security Risk
> Disabling TLS exposes your credentials and messages in plain text over the network.
> Only use this option in trusted local networks or testing environments.

Set `skiptlsverify=yes` when the homeserver's certificate cannot be verified, such as a self-signed one on its reverse proxy.
The connection stays encrypted, but Shoutrrr does not check which server it talks to.
A `skiptlsverify` send param also applies to that send only, including a login the send makes.
A custom HTTP client set through `SetHTTPClient` keeps its own TLS settings, so `skiptlsverify` does not change it.
The first send that skips certificate verification through Shoutrrr's own client logs a warning.

## Examples

```uri {filename="Basic Notification"}
matrix://USER:PASSWORD@matrix.example.com
```

```uri {filename="To Specific Room"}
matrix://USER:PASSWORD@matrix.example.com?rooms=!ROOM_ID:matrix.example.com
```

```uri {filename="With Room Alias"}
matrix://USER:PASSWORD@matrix.example.com?rooms=%23ROOM_ALIAS:matrix.example.com
```

```uri {filename="Multiple Rooms"}
matrix://USER:PASSWORD@matrix.example.com?rooms=!ROOM_ID:matrix.example.com,%23ROOM_ALIAS:matrix.example.com
```

```uri {filename="With Custom Port"}
matrix://USER:PASSWORD@matrix.example.com:8448?rooms=!ROOM_ID:matrix.example.com
```

```uri {filename="Without TLS (Not Recommended)"}
matrix://USER:PASSWORD@matrix.example.com?disabletls=yes&rooms=!ROOM_ID:matrix.example.com
```

