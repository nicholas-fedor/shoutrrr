# Ntfy

Upstream docs: <https://docs.ntfy.sh/publish/>

## URL Format

!!! info ""
    ntfy://__`HOST`__/__`TOPIC`__[?priority=__`PRIORITY`__][&tags=__`TAG_1`__,__`TAG_2`__][&title=__`TITLE`__]

--8<-- "docs/services/push/ntfy/config.md"

## Getting Started

Ntfy supports both the public [ntfy.sh](https://ntfy.sh) service and self-hosted instances. For the public service, simply use `ntfy.sh` as the host. For self-hosted instances, specify your server's hostname and port.
A URL without a host, such as `ntfy:///TOPIC`, uses `ntfy.sh`.

!!! example "Public ntfy.sh service"
    ```uri
    ntfy://ntfy.sh/TOPIC
    ```

!!! example "Self-hosted instance"
    ```uri
    ntfy://ntfy.example.com:8080/TOPIC
    ```

### Topics

Topic names may contain up to 64 letters, digits, underscores, and dashes, as ntfy [requires](https://docs.ntfy.sh/publish/#picking-a-topic).

### Reverse Proxies

For a server behind a reverse proxy, put its base path before the topic.
The base path cannot hold a `.` or `..` segment.

!!! example "Server behind a reverse proxy"
    ```uri
    ntfy://example.com/ntfy/TOPIC
    ```

Shoutrrr publishes such a message as [JSON](https://docs.ntfy.sh/publish/#publish-as-json) to the base path itself, here `https://example.com/ntfy/`.
The proxy must forward that path to the ntfy server's root.
ntfy then reads the topic from the JSON body.

!!! note "Why Shoutrrr does not post to the topic"
    Shoutrrr cannot tell whether a proxy strips the base path.
    On a server hosted at the root, ntfy would read `/ntfy/TOPIC` as the topic `ntfy` with a [sequence ID](https://docs.ntfy.sh/publish/#updating-deleting-notifications), and publish to the wrong topic.
    A request to the base path itself fails there with a "page not found" error instead.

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

!!! note
    Shoutrrr sends a `token` query parameter as `Authorization: Bearer ACCESS_TOKEN`. If you set both a `token` parameter and a username or password, the `token` parameter wins and Shoutrrr skips Basic auth.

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

!!! example "High-priority notification with tags"
    ```uri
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

!!! note
    Action buttons require JSON formatting. See the [upstream documentation](https://docs.ntfy.sh/publish/#action-buttons) for detailed syntax.

## TLS Configuration

Ntfy supports two TLS-related configuration options to handle different security scenarios:

- **`skiptlsverify`**: When set to `yes`, skips TLS certificate verification. This allows connections to servers with self-signed or invalid certificates, but still uses the HTTPS protocol. Use this option when you trust the server but the certificate cannot be verified by standard means.

- **`disabletls`**: When set to `yes`, disables TLS entirely and forces the use of the HTTP scheme instead of HTTPS. This makes the connection unencrypted and should only be used in secure, trusted environments or for testing purposes.

Both options can also be passed as send params, which apply to that send only.
A custom HTTP client set through `SetHTTPClient` keeps its own TLS settings, so `skiptlsverify` does not change it.
Shoutrrr logs a warning the first time a send skips certificate verification through its own client, and the first time a send goes out without TLS.

!!! warning "Deprecated"
    The `disabletlsverification` parameter is deprecated in favor of `skiptlsverify`, and the `scheme` parameter in favor of `disabletls`.
    Both still work and log a warning the first time they are used. A `scheme` of `http` turns TLS off, and any value other than `http` or `https` is rejected. In Go, the `Config.DisableTLSVerification` and `Config.Scheme` fields are deprecated in favor of `Config.SkipTLSVerify` and `Config.DisableTLS`.

!!! warning
    Using either of these options reduces the security of your connection. `DisableTLS` is particularly insecure as it transmits data in plain text. Only use these options when necessary and in controlled environments.

## Examples

!!! example "Basic notification"
    ```uri
    ntfy://ntfy.sh/TOPIC
    ```

!!! example "With authentication"
    ```uri
    ntfy://USERNAME:PASSWORD@ntfy.sh/TOPIC
    ```

!!! example "With access token"
    ```uri
    ntfy://ntfy.sh/TOPIC?token=ACCESS_TOKEN
    ```

!!! example "With parameters"
    ```uri
    ntfy://ntfy.sh/TOPIC?priority=4&tags=info,computer&title=Server+Update
    ```

!!! example "Delayed notification"
    ```uri
    ntfy://ntfy.sh/TOPIC?delay=1h&title=Meeting+in+1+hour
    ```

!!! example "With action button"
    ```uri
    ntfy://ntfy.sh/TOPIC?actions=[{"action":"view","label":"Open Dashboard","url":"https://dashboard.example.com"}]&title=Task+Completed
    ```
