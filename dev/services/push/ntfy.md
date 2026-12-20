# Ntfy

Upstream docs: <https://docs.ntfy.sh/publish/>

## URL Format

{{< callout type="info" >}}
ntfy://__`HOST`__/__`TOPIC`__[?priority=__`PRIORITY`__][&tags=__`TAG_1`__,__`TAG_2`__][&title=__`TITLE`__]
{{< /callout >}}

### URL Fields

* __Username__ - Auth username
  Default: *empty*
<br>URL part: User
* __Password__ - Auth password
  Default: *empty*
<br>URL part: Password
* __Host__ - Server hostname and port
  Default: `ntfy.sh`
<br>URL part: Host
* __Topic__ - Target topic name (__Required__)
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __actions__ - Custom user action buttons for notifications, see https://docs.ntfy.sh/publish/#action-buttons
  Default: *empty*

* __attach__ - URL of an attachment, see attach via URL
  Default: *empty*

* __cache__ - Cache messages
  Default: ✔ `yes`

* __click__ - Website opened when notification is clicked
  Default: *empty*

* __delay__ - Timestamp or duration for delayed delivery, see https://docs.ntfy.sh/publish/#scheduled-delivery
  Default: *empty*
  Aliases: `at`, `in`

* __disabletls__ - Send over HTTP instead of HTTPS
  Default: ❌ `no`

* __email__ - E-mail address for e-mail notifications
  Default: *empty*

* __filename__ - File name of the attachment
  Default: *empty*

* __firebase__ - Send to firebase
  Default: ✔ `yes`

* __icon__ - URL to use as notification icon
  Default: *empty*

* __markdown__ - Enable Markdown formatting, see https://docs.ntfy.sh/publish/#markdown-formatting
  Default: ❌ `no`

* __priority__ - Message priority with 1=min, 3=default and 5=max
  Default: `default`
  Possible values: `Min`, `Low`, `Default`, `High`, `Max`

* __scheme__ - Deprecated: use disabletls. Server protocol, http or https
  Default: `https`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `no`
  Deprecated: `disabletlsverification`

* __tags__ - List of tags that may or not map to emojis
  Default: *empty*

* __title__ - Message title
  Default: *empty*

* __token__ - Access token for Bearer auth, takes precedence over username and password
  Default: *empty*


## Getting Started

Ntfy supports both the public [ntfy.sh](https://ntfy.sh) service and self-hosted instances. For the public service, simply use `ntfy.sh` as the host. For self-hosted instances, specify your server's hostname and port.
A URL without a host, such as `ntfy:///TOPIC`, uses `ntfy.sh`.

```uri {filename="Public ntfy.sh service"}
ntfy://ntfy.sh/TOPIC
```

```uri {filename="Self-hosted instance"}
ntfy://ntfy.example.com:8080/TOPIC
```

### Topics

Topic names may contain up to 64 letters, digits, underscores, and dashes, as ntfy [requires](https://docs.ntfy.sh/publish/#picking-a-topic).

### Reverse Proxies

For a server behind a reverse proxy, put its base path before the topic.
The base path cannot hold a `.` or `..` segment.

```uri {filename="Server behind a reverse proxy"}
ntfy://example.com/ntfy/TOPIC
```

Shoutrrr publishes such a message as [JSON](https://docs.ntfy.sh/publish/#publish-as-json) to the base path itself, here `https://example.com/ntfy/`.
The proxy must forward that path to the ntfy server's root.
ntfy then reads the topic from the JSON body.

> [!NOTE] Why Shoutrrr does not post to the topic
> Shoutrrr cannot tell whether a proxy strips the base path.
> On a server hosted at the root, ntfy would read `/ntfy/TOPIC` as the topic `ntfy` with a [sequence ID](https://docs.ntfy.sh/publish/#updating-deleting-notifications), and publish to the wrong topic.
> A request to the base path itself fails there with a "page not found" error instead.

A message over ntfy's message size limit, 4096 bytes by default, is handled as follows.

| URL | Request body | Message over the limit |
| --- | --- | --- |
| Without a base path | Plain text | Sent as an attachment when the server allows [attachments](https://docs.ntfy.sh/config/#attachments), else rejected |
| With a base path | JSON | Rejected when the JSON body, after escaping, is over twice the limit. A shorter body is handled as plain text is |

### Authentication

If your ntfy server requires authentication, put a username and password in the URL, or pass an [access token](https://docs.ntfy.sh/publish/#access-tokens) with the `token` query parameter.
ntfy reads a Basic auth password with an empty username as an access token.
A token can therefore also go in the URL as the password, as in `ntfy://:ACCESS_TOKEN@ntfy.sh/TOPIC`.
Shoutrrr sends such a token as Basic auth with an empty username.

> [!NOTE]
> Shoutrrr sends a `token` query parameter as `Authorization: Bearer ACCESS_TOKEN`. If you set both a `token` parameter and a username or password, the `token` parameter wins and Shoutrrr skips Basic auth.

## Features

Ntfy offers several advanced features that enhance notification capabilities:

- __Action Buttons__: Add interactive buttons to notifications that can trigger HTTP requests, open URLs, or broadcast intents
- __Attachments__: Send files and images as attachments via URL or direct upload
- __Delayed Delivery__: Schedule notifications for future delivery using timestamps or duration strings
- __Email Notifications__: Forward notifications to email addresses for additional reach
- __Priority Levels__: Set message priority from 1 (min) to 5 (max) to control notification behavior
- __Tags and Emojis__: Add tags that automatically map to emojis for visual enhancement
- __Click Actions__: Specify URLs that open when notifications are tapped
- __Message Caching__: Control whether messages are cached for offline delivery

For complete feature documentation, see the [ntfy publish documentation](https://docs.ntfy.sh/publish/).

## Optional Parameters

Commonly used parameters can be added as query parameters to customize notifications:

- __`priority`__: Message priority level (1-5, where 1=min, 3=default, 5=max)
- __`title`__: Custom title for the notification
- __`tags`__: Comma-separated list of tags (e.g., `warning,alert` maps to ⚠️🚨)
- __`actions`__: JSON array of action buttons (see [action buttons docs](https://docs.ntfy.sh/publish/#action-buttons))
- __`delay`__: Schedule delivery (e.g., `5m` for 5 minutes, `2023-12-31T23:59:59Z` for specific time)
- __`email`__: Email address to send notification to
- __`click`__: URL to open when notification is clicked

```uri {filename="High-priority notification with tags"}
ntfy://ntfy.sh/TOPIC?priority=5&tags=warning,fire&title=System+Alert
```

### Message Level

A sender can set a message level with the `level` param, as `Params.SetLevel` does.
When neither the URL nor the send params set `priority`, the level picks the priority:

| Level   | Priority    |
|---------|-------------|
| Debug   | 2 (low)     |
| Info    | 3 (default) |
| Warning | 4 (high)    |
| Error   | 5 (max)     |

A `priority` in the URL or the send params takes precedence over the level, even when it is set to the default.

> [!NOTE]
> Action buttons require JSON formatting. See the [upstream documentation](https://docs.ntfy.sh/publish/#action-buttons) for detailed syntax.

## TLS Configuration

Ntfy supports two TLS-related configuration options to handle different security scenarios:

- **`skiptlsverify`**: When set to `yes`, skips TLS certificate verification. This allows connections to servers with self-signed or invalid certificates, but still uses the HTTPS protocol. Use this option when you trust the server but the certificate cannot be verified by standard means.

- **`disabletls`**: When set to `yes`, disables TLS entirely and forces the use of the HTTP scheme instead of HTTPS. This makes the connection unencrypted and should only be used in secure, trusted environments or for testing purposes.

Both options can also be passed as send params, which apply to that send only.
A custom HTTP client set through `SetHTTPClient` keeps its own TLS settings, so `skiptlsverify` does not change it.
Shoutrrr logs a warning the first time a send skips certificate verification through its own client, and the first time a send goes out without TLS.

> [!WARNING] Deprecated
> The `disabletlsverification` parameter is deprecated in favor of `skiptlsverify`, and the `scheme` parameter in favor of `disabletls`.
> Both still work and log a warning the first time they are used. A `scheme` of `http` turns TLS off, and any value other than `http` or `https` is rejected. In Go, the `Config.DisableTLSVerification` and `Config.Scheme` fields are deprecated in favor of `Config.SkipTLSVerify` and `Config.DisableTLS`.

> [!WARNING]
> Using either of these options reduces the security of your connection. `DisableTLS` is particularly insecure as it transmits data in plain text. Only use these options when necessary and in controlled environments.

## Examples

```uri {filename="Basic notification"}
ntfy://ntfy.sh/TOPIC
```

```uri {filename="With authentication"}
ntfy://USERNAME:PASSWORD@ntfy.sh/TOPIC
```

```uri {filename="With access token"}
ntfy://ntfy.sh/TOPIC?token=ACCESS_TOKEN
```

```uri {filename="With parameters"}
ntfy://ntfy.sh/TOPIC?priority=4&tags=info,computer&title=Server+Update
```

```uri {filename="Delayed notification"}
ntfy://ntfy.sh/TOPIC?delay=1h&title=Meeting+in+1+hour
```

```uri {filename="With action button"}
ntfy://ntfy.sh/TOPIC?actions=[{"action":"view","label":"Open Dashboard","url":"https://dashboard.example.com"}]&title=Task+Completed
```

