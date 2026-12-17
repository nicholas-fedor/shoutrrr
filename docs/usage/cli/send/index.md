# Send

## Overview

The `send` command delivers a notification to one or more service URLs at the same time.

## Usage

```bash title="Send Command Syntax"
shoutrrr send [FLAGS] [URL] [MESSAGE]
```

| Flag                    | Description                                                               |
|-------------------------|---------------------------------------------------------------------------|
| `-h, --help`            | Displays help for the `send` command.                                     |
| `-m, --message string`  | The message to send. Use `-` to read it from stdin.                       |
| `-t, --title string`    | The title, for services that show one.                                    |
| `-u, --url stringArray` | A service URL to send to. Repeat the flag to send to several services.    |
| `-v, --verbose`         | Logs the masked URLs, the message, and each service's progress to stderr. |

!!! Note
    A URL and a message are required.
    They can be given with `--url` and `--message`, as positional arguments, or with the `SHOUTRRR_URL` and `SHOUTRRR_MESSAGE` environment variables.
    Positional arguments fill the URL and then the message, skipping any given as flags.
    For example, `send --url URL "Hello"` sends `Hello`.
    An argument with no flag left to fill is an error.
    Flags and arguments take precedence over environment variables.
    When the URL comes from `SHOUTRRR_URL` and no message is given, the message is read from stdin.
    See the [CLI overview](../index.md#environment_variables) for all environment variables.

### URL

- A URL given more than once is sent to once.
- The command fails before sending anything when a URL names no service or holds a setting its service rejects.
- The error names the URL by its position, such as `URL 2`. It leaves the URL out.

### Message

- The message body. When set to `-`, the message is read from stdin until it ends.

### Title

- An optional title for services that show one.

### Output

- A successful send prints nothing, apart from warnings from the services, such as a deprecated setting or a connection without TLS.
- The [Logger](../../../services/specialized/logger/index.md) service writes each notification to stderr.
- When a service does not deliver the notification, the command names each such service by its position among the URLs and gives the reason. The other services are still sent to.
- Positions count from 1 in the order the URLs were given, with a URL given more than once counted where it first appears.
- See the [CLI overview](../index.md#exit_codes) for the exit codes.

### Verbose

- Before sending, lists each URL with secrets such as tokens and passwords replaced by `REDACTED`, the start of the message up to 100 characters, and the title when one is given.
- Logs each service's progress while sending, then the number of services the notification was sent to.

## Examples

The examples send to a Discord webhook.
The last one also sends to an ntfy topic.
Replace the following:

- `TOKEN`: the token of the Discord webhook
- `WEBHOOK_ID`: the ID of the Discord webhook
- `TOPIC`: the ntfy topic

The [Discord](../../../services/chat/discord/index.md) and [ntfy](../../../services/push/ntfy/index.md) pages show where to find these values.

<!-- markdownlint-disable -->
### Send a Notification to a Single Service URL

!!! Example
    ```bash title="Send Command with Discord URL"
    shoutrrr send --url "discord://TOKEN@WEBHOOK_ID" --message "Hello, Discord!"
    ```

    The command prints nothing and exits with `0` once Discord accepts the notification.

### Send a Notification with a Title

!!! Example
    ```bash title="Send Command with Title"
    shoutrrr send "discord://TOKEN@WEBHOOK_ID" "Hello, Discord!" --title "Test Notification"
    ```

### Send a Notification with Verbose Output

!!! Example
    ```bash title="Send Command with Verbose Output"
    shoutrrr send --url "discord://TOKEN@WEBHOOK_ID" --message "Hello, Discord!" --verbose
    ```

    ```text title="Expected Output"
    URL: discord://REDACTED@WEBHOOK_ID
    Message: Hello, Discord!
    Sent to 1 service(s)
    ```

### Send a Notification with Message from Stdin

!!! Example
    ```bash title="Send Command with Stdin Input"
    echo "Hello from stdin!" | shoutrrr send --url "discord://TOKEN@WEBHOOK_ID" --message -
    ```

### Send to Several Services

!!! Example
    ```bash title="Send Command with Multiple URLs"
    shoutrrr send --url "discord://TOKEN@WEBHOOK_ID" --url "ntfy://ntfy.sh/TOPIC" --message "Hello!"
    ```

    When one service fails, the command names it and exits with `69`.

    ```text title="Expected Output"
    shoutrrr: sending failed for 1 of 2 service(s)
      URL 2 (ntfy): failed to send ntfy notification: ...
    ```
<!-- markdownlint-restore -->
