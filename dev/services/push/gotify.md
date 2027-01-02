# Gotify

Shoutrrr integrates with Gotify to enable sending notifications from command-line tools, scripts, or applications.

Gotify is a self-hosted notification service that allows you to send push notifications to your devices. It provides a simple REST API for sending messages and supports various features like priorities, custom titles, and additional metadata through extras.

For more information about Gotify, visit the [official Gotify documentation](https://gotify.net/docs/).

## URL Format

{{< url-format >}}
gotify://__`HOST`__[:__`PORT`__][/__`PATH`__]/__`TOKEN`__
{{< /url-format >}}

### URL Fields

* __Host__ - Server hostname (and optionally port) (__Required__)
<br>URL part: Host and Port
* __Path__ - Server subpath
  Default: *empty*
<br>URL part: Path
* __Token__ - Application token (__Required__)
<br>URL part: Path 2

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __date__ - Deprecated: not sent, because Gotify sets the date of each message
  Default: *empty*

* __disabletls__ - Send over HTTP instead of HTTPS
  Default: ❌ `No`

* __extras__ - Custom key-value pairs to send with each message, as a JSON object
  Default: *empty*

* __priority__ - Message priority, higher being more important
  Default: `0`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`
  Deprecated: `insecureskipverify`

* __title__ - Notification title
  Default: `Shoutrrr notification`

* __useheader__ - Send the token in the X-Gotify-Key header instead of the URL query
  Default: ✔ `Yes`


## API Endpoint

Shoutrrr sends notifications to Gotify using the REST API endpoint `POST /message`.
The request includes the notification data as JSON in the request body.
It sends the token in the `X-Gotify-Key` header, or in the `token` query parameter when `useheader` is `no`.

## Configuration Parameters

### Token Requirements

> [!NOTE]
> Tokens are generated within the Gotify web interface when creating applications.

Shoutrrr sends with an application token.
Gotify 3.0 and later issue application tokens that start with `gtfya.` followed by at least 43 characters.
Tokens from earlier Gotify versions are exactly 15 characters long and start with the letter 'A'.
They can contain uppercase and lowercase letters, numbers, and the special characters '.', '-', and '_'.
Gotify 3 still accepts these earlier tokens.

Client tokens, which start with `gtfyc.` or with the letter 'C', cannot be used.
Gotify accepts a message sent with a client token only when it names an application ID, which Shoutrrr does not send.

> [!WARNING] Token Validation
> Shoutrrr rejects a URL whose token is missing or is not an application token, with the error `invalid gotify token`.
> For a client token, the error adds `client tokens need an application ID, so use an application token`.

### Extras Field Support

The `extras` parameter allows you to include additional metadata in the notification payload sent to Gotify. This is passed as a JSON object and can be used for features like actions, images, or custom data that Gotify supports.

```uri {filename="With extras for actions"}
gotify://gotify.example.com/TOKEN?extras=%7B%22action%22%3A%22view%22%2C%22url%22%3A%22https%3A%2F%2Fexample.com%22%7D
```

This sends a notification with an action button that opens `https://example.com` when clicked.

```uri {filename="With extras for images"}
gotify://gotify.example.com/TOKEN?extras=%7B%22image%22%3A%22https%3A%2F%2Fexample.com%2Fimage.png%22%7D
```

This includes an image URL in the notification.

The JSON is percent-encoded in the URL.
The `shoutrrr generate gotify` command and the docs playground take it as plain JSON and encode it.

### Disable TLS

The `disabletls` parameter can be set to `yes` to disable TLS entirely, forcing the use of HTTP instead of HTTPS. This is useful for:

- Self-signed certificates in development environments
- Internal Gotify servers with custom CA certificates
- Testing with local Gotify instances

Disabling TLS does not skip certificate verification. If the server redirects to HTTPS, its certificate is still verified unless `skiptlsverify` is also set. Shoutrrr logs a warning the first time it sends without TLS.

> [!CAUTION] Security Risk
> Disabling TLS makes all communication unencrypted and vulnerable to interception. Only use this option in trusted, isolated networks.

### Skip TLS Certificate Verification

The `skiptlsverify` parameter can be set to `yes`, in the URL or in the send params, to skip TLS certificate verification while still using HTTPS. This maintains encrypted communication but bypasses certificate validation. This is useful for:

- Self-signed certificates in development environments
- Internal Gotify servers with custom CA certificates
- Testing with certificates that don't match the hostname

Shoutrrr logs a warning the first time it sends without verifying the certificate. It logs no warning when the program using Shoutrrr supplies its own HTTP client, because that client's TLS settings apply.

> [!CAUTION] Security Risk
> Skipping certificate verification makes connections vulnerable to man-in-the-middle attacks. Only use this option when you trust the network path to the server.

> [!WARNING] Deprecated
> The `insecureskipverify` parameter is deprecated in favor of `skiptlsverify`.
> It still works and logs a warning the first time it is used, and `skiptlsverify` takes precedence when both are set. In Go, the `Config.InsecureSkipVerify` field is likewise deprecated in favor of `Config.SkipTLSVerify`.

### Priority Levels

Shoutrrr imposes no priority range and sends the priority as given.
A higher priority means a more important message.
Gotify's clients decide how intrusive each priority is, as [Gotify's priority docs](https://gotify.net/docs/priority) describe for the Android app:

| Notification                                 | Priority |
| -------------------------------------------- | -------- |
| No notification                              | 0        |
| Icon in notification bar                     | 1 - 3    |
| Icon in notification bar + Sound             | 4 - 7    |
| Icon in notification bar + Sound + Vibration | 8 - 10   |

The Android app treats a priority below 0 like 0 and one above 10 like 10.
The WebUI plays a sound for priority 4 or higher.

When neither the URL nor the send params set a priority, Shoutrrr leaves it out of the message, and Gotify applies the application's default priority.
A priority set explicitly is always sent, including 0.

#### Message Level

A sender can set a message level with the `level` param, as `Params.SetLevel` does.
When neither the URL nor the send params set a priority, the level picks one from each band of the Android app above:

| Level   | Priority                |
|---------|-------------------------|
| Debug   | 2                       |
| Info    | The application default |
| Warning | 5                       |
| Error   | 8                       |

A priority set in the URL or the send params, including 0, takes precedence over the level.

### Custom Title

The `title` parameter allows you to set a custom title for your notification. If not specified, Shoutrrr uses the default title "Shoutrrr notification". Titles should be concise and descriptive to help users quickly identify the notification's purpose.

### Date

> [!WARNING] Deprecated
> The `date` parameter is deprecated and has no effect.
> Gotify stamps each message with the server time when it receives it, so Shoutrrr accepts `date` in URLs and params for compatibility but does not send it, and logs a warning the first time it is set.

### Use Header Authentication

By default, Shoutrrr sends the Gotify token in the `X-Gotify-Key` HTTP header, as Gotify's documentation shows.
The request URL carries no token.
A redirect to another host, or from HTTPS to HTTP, fails the send, so the header does not reach another server.
A program that supplies its own HTTP client uses that client's redirect policy instead.
Server and proxy access logs record request URLs, so a token in the URL can end up in them.

Setting the `useheader` parameter to `no` sends the token as a query parameter in the request URL (`?token=...`) instead.

```uri {filename="Sending the token in the query"}
gotify://gotify.example.com/TOKEN?useheader=no
```

This sends the token in the request URL, as `/message?token=TOKEN`.

> [!NOTE]
> A program that builds a `gotify.Config` in Go sets `UseHeader` to `true` to send the token in the header.
> A config that leaves it `false` sends the token in the query, and its URL says `useheader=No`.

## Input Validation

Shoutrrr validates input parameters before sending notifications to Gotify to ensure data integrity and prevent common errors.

### Message Requirements

Messages must contain at least one character. Empty messages are not allowed.

> [!CAUTION] Validation Failure Example
>
> ```bash
> shoutrrr send --url "gotify://gotify.example.com/TOKEN" --message ""
> ```
>
> **Error**: `message cannot be empty`

## Examples

```uri {filename="Common usage"}
gotify://gotify.example.com:443/TOKEN?title=Great+News&priority=1
```

```uri {filename="With subpath"}
gotify://gotify.example.com:443/path/to/gotify/TOKEN?title=Great+News&priority=1
```

The subpath cannot hold a `.` or `..` segment.

```uri {filename="With all parameters"}
gotify://gotify.example.com/TOKEN?title=System+Alert&priority=5&disabletls=yes&extras=%7B%22action%22%3A%22view%22%2C%22url%22%3A%22https%3A%2F%2Fexample.com%2Falert%22%2C%22image%22%3A%22https%3A%2F%2Fexample.com%2Falert.png%22%7D
```

```uri {filename="Minimal configuration"}
gotify://gotify.example.com/TOKEN
```

```uri {filename="With custom title and low priority"}
gotify://gotify.example.com/TOKEN?title=Info&priority=1
```

```uri {filename="With TLS disabled for self-signed certificates"}
gotify://gotify.example.com:8080/TOKEN?disabletls=yes
```

```uri {filename="With TLS certificate verification skipped"}
gotify://gotify.example.com/TOKEN?skiptlsverify=yes
```

## Security Considerations

### Authentication Security

- **Keep header authentication on** (the default), so tokens stay out of request URLs
- Store URLs containing tokens securely and avoid sharing them in logs or version control
- Rotate tokens regularly through the Gotify web interface

### Network Security

- Always use HTTPS (default) for production deployments
- Only disable TLS (`disabletls=yes`) or skip certificate verification (`skiptlsverify=yes`) in trusted development environments
- Consider using Gotify behind a reverse proxy with additional authentication layers

### Token Management

- Tokens are application-specific in Gotify
- Each application can have its own token with specific permissions
- Delete unused applications and tokens immediately

## Troubleshooting

### Common Issues

#### Connection Failed

**Error**: `failed to send notification to Gotify`

**Possible causes:**

- Invalid or unreachable server URL
- Network connectivity issues
- Firewall blocking outbound connections

**Solutions:**

- Verify the Gotify server is running and accessible
- Check network connectivity and firewall rules
- Ensure the correct host and port are specified

#### Authentication Failed

**Error**: `invalid gotify token`

**Possible causes:**

- Incorrect token format (a `gtfya.` token from Gotify 3.0 or later, or 15 chars starting with 'A' from earlier versions)
- A client token instead of an application token
- Token has been revoked or expired
- Wrong token for the application

**Solutions:**

- Verify the token format matches your Gotify version
- Regenerate token in Gotify web interface
- Ensure you're using the correct application token

#### TLS Certificate Issues

**Error**: TLS certificate verification failed

**Solutions:**

- For self-signed certificates, use `skiptlsverify=yes` to skip verification while maintaining HTTPS
- For development/testing with HTTP, use `disabletls=yes` to disable TLS entirely
- Install proper certificates on the Gotify server
- Verify the certificate is valid and not expired

#### Validation Errors

##### Empty Messages

**Error**: `message cannot be empty`

**Possible causes:**

- No message provided in the request
- Message parameter is an empty string

**Solutions:**

- Always include a non-empty message in your notification
- Check that your message parameter is properly set

##### Malformed Extras JSON

**Error**: `failed to parse extras JSON` when the URL is read.
A malformed extras param does not fail the send.
It logs the warning `extras param not parsed, using the configured extras` with a `failed to unmarshal extras JSON` error.
The send then uses the configured extras.

**Possible causes:**

- Invalid JSON syntax in the extras parameter
- Improper URL encoding of the JSON string
- Missing quotes or brackets in JSON structure

**Solutions:**

- Validate JSON syntax using a JSON validator
- Ensure proper URL encoding when passing JSON in URLs
- Test extras JSON separately before including in URLs

#### Error Handling Patterns

Shoutrrr employs several error handling strategies for malformed inputs:

- **Early Validation**: Parameters are validated before API requests to fail fast
- **Graceful Degradation**: Non-critical validation failures (like invalid extras in send params) allow notifications to proceed with defaults
- **Detailed Error Messages**: Specific error messages help identify the exact validation issue
- **Fallback Behavior**: When possible, invalid inputs fall back to sensible defaults rather than failing completely

### Testing Your Configuration

You can test your Gotify configuration using the Shoutrrr CLI:

```bash
shoutrrr verify --url "gotify://gotify.example.com/TOKEN"
```

This validates the URL format and service configuration. To send a test notification, use:

```bash
shoutrrr send --url "gotify://gotify.example.com/TOKEN" --message "Test notification"
```

### Gotify Server Logs

Check the Gotify server logs for additional error details. Common log locations:

- Docker: `docker logs gotify_container`
- Systemd: `journalctl -u gotify`
- Binary: Check the log file specified in your Gotify configuration

### Getting Help

- Check the [Gotify documentation](https://gotify.net/docs/) for server setup and configuration
- Report issues on the [Shoutrrr GitHub repository](https://github.com/nicholas-fedor/shoutrrr)

