# Email

Shoutrrr can send notifications as email over SMTP.
It talks to any RFC 5321 server (Gmail, Microsoft 365, self-hosted Postfix, and similar) using a single service URL.

## URL Format

{{< callout type="info" >}}
smtp://[__`USERNAME`__[:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/?fromaddress=__`FROM_ADDRESS`__&toaddresses=__`TO_ADDRESS_1`__[,__`TO_ADDRESS_2`__,...][&subject=__`SUBJECT`__][&auth=__`AUTH`__][&encryption=__`ENCRYPTION`__][&useStartTLS={yes|no}][&useHTML={yes|no}][&clientHost=__`CLIENT_HOST`__][&requirestarttls={yes|no}][&skiptlsverify={yes|no}][&timeout=__`DURATION`__][&clientid=__`CLIENT_ID`__][&clientsecret=__`CLIENT_SECRET`__][&refreshtoken=__`REFRESH_TOKEN`__][&scopes=__`SCOPES`__][&tokenurl=__`TOKEN_URL`__]
{{< /callout >}}

### URL Fields

* __Username__ - SMTP server username
  Default: *empty*
<br>URL part: User
* __Password__ - SMTP server password, or the OAuth2 access token
  Default: *empty*
<br>URL part: Password
* __Host__ - SMTP server hostname or IP address (__Required__)
<br>URL part: Host
* __Port__ - SMTP server port, common ones are 25, 465, 587 or 2525
  Default: `25`
<br>URL part: Port

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __fromaddress__ - E-mail address that the mail are sent from, optionally as Name <address> (__Required__)
  Aliases: `from`

* __toaddresses__ - List of recipient e-mails, each optionally as Name <address> (__Required__)
  Aliases: `to`

* __auth__ - SMTP authentication method
  Default: `Unknown`
  Possible values: `Unknown`, `None`, `Plain`, `CRAMMD5`, `OAuth2`, `Login`

* __clienthost__ - SMTP client hostname
  Default: `localhost`

* __clientid__ - OAuth2 client ID, for getting the access token
  Default: *empty*

* __clientsecret__ - OAuth2 client secret, for getting the access token
  Default: *empty*

* __encryption__ - Encryption method
  Default: `Auto`
  Possible values: `Auto`, `None`, `ExplicitTLS`, `ImplicitTLS`

* __fromname__ - Name of the sender
  Default: *empty*

* __refreshtoken__ - OAuth2 refresh token, for refreshing the access token
  Default: *empty*

* __requirestarttls__ - Fail if StartTLS is enabled but unsupported
  Default: ❌ `No`

* __scopes__ - OAuth2 scopes, for the client credentials grant
  Default: *empty*

* __skiptlsverify__ - Whether to skip TLS certificate verification
  Default: ❌ `No`

* __subject__ - The subject of the sent mail
  Default: *empty*
  Aliases: `title`

* __timeout__ - Timeout for the SMTP connection and session
  Default: `10s`

* __tokenurl__ - OAuth2 token endpoint, for getting the access token
  Default: *empty*

* __usehtml__ - Whether the message being sent is in HTML
  Default: ❌ `No`

* __usestarttls__ - Whether to use StartTLS encryption
  Default: ✔ `Yes`
  Aliases: `starttls`


## Getting Started

Every SMTP URL needs a `host`, a `fromaddress`, and at least one `toaddresses` recipient.

A `Username` and `Password` are required only when the server expects authentication.

```uri {filename="Minimal authenticated send"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&requirestarttls=yes
```

Connects to `mail.example.com` on port 587, authenticates as `user`, and sends to `ops@example.com`.

## Configuration Parameters

### Host and Port

- `Host` is the SMTP server hostname or IP address and is required.
- `Port` defaults to `25`.

Common ports:

- __25__: traditional SMTP (often blocked on residential networks)
- __587__: submission with STARTTLS
- __465__: implicit TLS (SMTPS)
- __2525__: alternate submission port used by some providers

```uri {filename="Submission on 587"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&requirestarttls=yes
```

### Username and Password

- `Username` and `Password` are the SMTP credentials.
- Both default to empty.
- Leave them empty for servers that allow unauthenticated relay.
- For `auth=OAuth2`, put the access token in the password field, or leave it empty and set the [refresh settings](#oauth2-token-refresh) or the [client credentials settings](#oauth2-client-credentials).

```uri {filename="No credentials"}
smtp://mail.example.com:25/?fromaddress=alerts@example.com&toaddresses=ops@example.com&auth=None
```

### From Address and From Name

- `fromaddress` (alias `from`) is the sender and is required.
  It is a bare address, such as `alerts@example.com`.
  It can also carry a display name, as in `Alerts <alerts@example.com>`.
- `fromname` is an optional display name shown by mail clients.
  When it is set, it replaces a display name given in `fromaddress`.

The SMTP envelope (`MAIL FROM`) carries the bare address, and the From header shows the display name.

```uri {filename="Named sender"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&fromname=Shoutrrr&toaddresses=ops@example.com&requirestarttls=yes
```

### Recipients

- `toaddresses` (alias `to`) is a comma-separated list of recipient addresses and is required.
- Each recipient is a bare address or an address with a display name, such as `Ops Team <ops@example.com>`.
  The SMTP envelope (`RCPT TO`) carries the bare address, and the To header shows the display name.
- The list is split at commas, so a display name in `toaddresses` cannot contain one.
- Plus-tags in addresses (`user+tag@example.com`) are preserved and spaces that come from URL-decoding `+` are turned back into `+`.
  Spaces in a display name stay spaces.
- Spaces around each address, such as after a comma, are ignored.
  To start an address with a literal `+`, write it as `%2B`.

```uri {filename="Multiple recipients"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com,oncall@example.com&requirestarttls=yes
```

```uri {filename="Recipient with a display name"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=Alerts+%3Calerts@example.com%3E&toaddresses=Ops+Team+%3Cops@example.com%3E&requirestarttls=yes
```

```uri {filename="Plus-address recipient"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops+prod@example.com&requirestarttls=yes
```

### Address Format

Each address in `fromaddress` and `toaddresses` must be one complete e-mail address, as RFC 5322 defines it.
The service rejects an address it cannot read when the URL is read.
A local name without a domain, such as `root`, is one example.
In a URL, write `<` as `%3C` and `>` as `%3E`.
Write a space in a display name as `+` or `%20`.

### Subject

- `subject` (alias `title`) is the email subject.
- When the URL omits `subject`, the header is empty.

```uri {filename="Custom subject"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&subject=Disk%20space%20low&requirestarttls=yes
```

### Authentication

`auth` selects the SMTP AUTH method. Default: `Unknown`.

| Value     | Behavior                                                                              |
|-----------|---------------------------------------------------------------------------------------|
| `None`    | No AUTH                                                                               |
| `Plain`   | AUTH PLAIN (username and password)                                                    |
| `Login`   | AUTH LOGIN, for servers that do not support PLAIN                                     |
| `CRAMMD5` | AUTH CRAM-MD5                                                                         |
| `OAuth2`  | SASL XOAUTH2 with the access token in the password field, or one from the token endpoint |
| `Unknown` | `OAuth2` if a refresh token or scopes are set, `Plain` if a username is set, otherwise `None` |

`Plain`, `Login`, and `OAuth2` refuse to send credentials on an unencrypted connection unless the server name is `localhost`, `127.0.0.1`, or `::1`.

Microsoft 365 is retiring `Plain` and `Login` for SMTP AUTH.
The [Microsoft 365 guide](../../../guides/microsoft-365/) covers the OAuth2 alternatives.

```uri {filename="AUTH LOGIN"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&auth=Login&requirestarttls=yes
```

```uri {filename="OAuth2 access token"}
smtp://USERNAME:ACCESS_TOKEN@smtp.gmail.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&auth=OAuth2&requirestarttls=yes
```

The access token is used as is.
It expires after about an hour, so set the [refresh settings](#oauth2-token-refresh) or the [client credentials settings](#oauth2-client-credentials) for a URL that keeps working.

### OAuth2 Token Refresh

With a refresh token, Shoutrrr gets a current access token from the provider's token endpoint before it connects to the SMTP server.

- `refreshtoken` is the OAuth2 refresh token.
- `clientid` is the OAuth2 client ID.
- `clientsecret` is the OAuth2 client secret, which public clients leave empty.
- `tokenurl` is the provider's token endpoint.
- The token URL must use HTTPS, except for HTTP to `localhost`, `127.0.0.1`, or `::1`.
- Setting a refresh token selects `auth=OAuth2` by default.
- Any other `auth` value with refresh settings is an error.
- The password is ignored when a refresh token is set.
- An access token is reused until it expires.
- When the server rejects an access token, the next send gets a new one.
- When the provider returns a new refresh token, later refreshes by the same service use it.
- The URL keeps the original refresh token.

The [OAuth2 generator](../../../usage/cli/generate/#oauth2) writes these settings for you.

| Provider      | Token URL                                                      | Notes                                                                                                                                                                         |
|---------------|----------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Gmail         | `https://oauth2.googleapis.com/token`                          | Use the scope `https://mail.google.com/`. A project whose consent screen is in testing gets refresh tokens that expire after 7 days.                                          |
| Microsoft 365 | `https://login.microsoftonline.com/TENANT_ID/oauth2/v2.0/token` | Add the `offline_access` scope next to `https://outlook.office.com/SMTP.Send` to get a refresh token. Refresh tokens expire after 90 days, so generate a new URL before then. |

```uri {filename="OAuth2 with a refresh token"}
smtp://alerts%40example.com@smtp.gmail.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&auth=OAuth2&clientid=CLIENT_ID&clientsecret=CLIENT_SECRET&refreshtoken=REFRESH_TOKEN&tokenurl=https%3A%2F%2Foauth2.googleapis.com%2Ftoken&requirestarttls=yes
```

Shoutrrr refreshes the access token as needed.
When writing the URL by hand, percent-encode the values, as the example does for the token URL.

### OAuth2 Client Credentials

With the client credentials grant, an application gets its access token with its own client ID and secret, without a user's sign-in or a refresh token.
Shoutrrr requests a current access token from the provider's token endpoint before it connects to the SMTP server.

- `clientid` is the OAuth2 client ID.
- `clientsecret` is the OAuth2 client secret, which this grant requires.
- `scopes` lists the scopes to request, separated by commas.
- `tokenurl` is the provider's token endpoint.
- The username is the mailbox the application sends as.
- The token URL must use HTTPS, except for HTTP to `localhost`, `127.0.0.1`, or `::1`.
- Setting scopes selects `auth=OAuth2` by default.
- Scopes with a refresh token are an error, since a refresh request sends no scopes.
- The password is ignored when scopes are set.
- An access token is reused until it expires.
- When the server rejects an access token, the next send gets a new one.

The [Microsoft 365 guide](../../../guides/microsoft-365/) shows how to set up client credentials for Exchange Online.

### Encryption

- `encryption` selects how TLS is applied. Default: `Auto`.
- `usestarttls` defaults to yes and is independent of `encryption`.
- `encryption=None` still attempts STARTTLS unless you also set `usestarttls=no`.

| Value         | Behavior                                                                                             |
|---------------|------------------------------------------------------------------------------------------------------|
| `None`        | No implicit TLS. STARTTLS is still attempted unless `usestarttls=no`                                 |
| `ExplicitTLS` | STARTTLS after connect when `usestarttls` is enabled. With `usestarttls=no` the session is plaintext |
| `ImplicitTLS` | TLS from the first byte (typical for port 465)                                                       |
| `Auto`        | Implicit TLS on port 465, otherwise STARTTLS when `usestarttls` is enabled                           |

```uri {filename="Implicit TLS on 465"}
smtp://USERNAME:PASSWORD@mail.example.com:465/?fromaddress=alerts@example.com&toaddresses=ops@example.com&encryption=ImplicitTLS
```

### StartTLS

- `usestarttls` (alias `starttls`) defaults to yes.
- When enabled and the server does not advertise STARTTLS, Shoutrrr logs a warning once and continues unencrypted unless `requirestarttls` is set.
- Shoutrrr also logs a warning the first time a session sends without TLS, whatever the reason.

> [!NOTE] Configs built in Go
> A `smtp.Config` built in Go gets the URL defaults for the fields it leaves unset, except STARTTLS.
> An unset `Auth` is `Unknown`, which picks the method from the credentials, and an unset `Encryption` is `Auto`.
> An unset `UseStartTLS` is false, so set it to `true` to use STARTTLS.
> Without TLS, the `Plain` and `Login` methods refuse to send credentials to a server other than localhost.

```uri {filename="Disable STARTTLS"}
smtp://USERNAME:PASSWORD@mail.example.com:25/?fromaddress=alerts@example.com&toaddresses=ops@example.com&usestarttls=no
```

### Require StartTLS

- `requirestarttls` defaults to no.
- When yes, send fails if STARTTLS is enabled but the server does not support it.

```uri {filename="Fail closed without STARTTLS"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&requirestarttls=yes
```

### Skip TLS Certificate Verification

- `skiptlsverify` defaults to no.
- When TLS is negotiated, `yes` disables server certificate verification. It does not enable TLS.
- Shoutrrr logs a warning the first time a TLS session skips verification.

> [!CAUTION] Security Risk
> Skipping certificate verification makes the connection vulnerable to man-in-the-middle attacks.
> Only use this on networks you trust, such as a lab or an internal mail relay with a private CA.

```uri {filename="Skip verify on an internal relay"}
smtp://USERNAME:PASSWORD@mail.internal:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&skiptlsverify=yes&requirestarttls=yes
```

### HTML Body

- `usehtml` defaults to no.
- When yes, the message is sent as `multipart/alternative` with a `text/plain` part and a `text/html` part.
- The same message string is used for both parts.
- The HTML part is sent __as-is__.

```uri {filename="HTML notification"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&usehtml=yes&requirestarttls=yes
```

Pass HTML as the message body, for example `<p>Disk usage is <strong>92%</strong>.</p>`.

### Client Host

- `clienthost` is the hostname sent in the SMTP `EHLO`/`HELO` handshake.
- Default: `localhost`.
- Set it to `auto` to use the operating system hostname (falling back to `localhost` if lookup fails).

```uri {filename="Auto client host"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&clienthost=auto&requirestarttls=yes
```

### Timeout

- `timeout` is a Go duration covering the TCP/TLS dial and the SMTP session (EHLO, AUTH, DATA, QUIT).
- Default: `10s`.
- A caller's context deadline takes its place, whether it is earlier or later.
- With no sender timeout set, the router waits this long for SMTP, including values above 10s. A positive `SenderOptions.Timeout` is the exact fixed timeout for every service on that sender.

```uri {filename="Thirty-second timeout"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&timeout=30s&requirestarttls=yes
```

## Message Templates

- SMTP templates are only available via the __Shoutrrr API__.
- They are not URL or CLI parameters.
- IDs are `"plain"` and `"HTML"`.
- The template data map has a `message` key.

A template can wrap the message body in a `<div>`.

```go
err := service.SetTemplateString("HTML", `<div>{{ .message }}</div>`)
```

If you want a `<pre>` wrapper around an HTML part, include it in the message or set an `"HTML"` template.

```go
err := service.SetTemplateString("HTML", `<pre>{{ .message }}</pre>`)
```

## Examples

```uri {filename="STARTTLS on port 587"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&requirestarttls=yes
```

```uri {filename="Implicit TLS on port 465"}
smtp://USERNAME:PASSWORD@mail.example.com:465/?fromaddress=alerts@example.com&toaddresses=ops@example.com&encryption=ImplicitTLS
```

```uri {filename="HTML body"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops@example.com&usehtml=yes&subject=Alert&requirestarttls=yes
```

```uri {filename="Plus-address recipient"}
smtp://USERNAME:PASSWORD@mail.example.com:587/?fromaddress=alerts@example.com&toaddresses=ops+prod@example.com&requirestarttls=yes
```

```uri {filename="Unauthenticated local relay"}
smtp://127.0.0.1:25/?fromaddress=alerts@example.com&toaddresses=ops@example.com&auth=None&usestarttls=no
```

