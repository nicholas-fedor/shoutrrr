# Verify

## Overview

The `verify` command checks that a service URL names a known service and holds settings that the service accepts, then prints each setting with its value.
Nothing is sent.

## Usage

```bash title="Verify Command Syntax"
shoutrrr verify [FLAGS] [URL]
```

| Flag                    | Description                                                                                 |
|-------------------------|---------------------------------------------------------------------------------------------|
| `-h, --help`            | Displays help for the `verify` command.                                                     |
| `-u, --url stringArray` | The service URL to check.                                                                   |
| `-x, --show-sensitive`  | Prints secrets such as tokens and passwords. By default, they are replaced with `REDACTED`. |

!!! Note
    Exactly one URL is required.
    It can be given with `--url`, as a positional argument, or with the `SHOUTRRR_URL` environment variable.
    Giving it both with `--url` and as an argument is an error.
    Either one takes precedence over the environment variable.

### Output

- The settings go to stdout.
- A URL that names no service or holds a setting its service rejects fails with the reason on stderr and exit code `78`. The reason never includes the URL's secrets.

## Examples

Replace `TOKEN` and `WEBHOOK_ID` with the token and ID of a Discord webhook, which the [Discord](../../../services/chat/discord/index.md) page shows how to find.

<!-- markdownlint-disable -->
### Verify a Valid Discord URL

!!! Example
    ```bash title="Verify Discord URL"
    shoutrrr verify "discord://TOKEN@WEBHOOK_ID"
    ```

    The output lists every Discord setting, with these two among them.

    ```text title="Expected Output"
    Token      REDACTED              <URL: User> <Required>
    WebhookID  WEBHOOK_ID            <URL: Host> <Required>
    ```

    Add `--show-sensitive` to display the token.

### Verify a URL for an Unknown Service

!!! Example
    ```bash title="Verify Invalid URL"
    shoutrrr verify "invalid://TOKEN"
    ```

    ```text title="Expected Output"
    shoutrrr: invalid service URL: unknown service: "invalid"
    ```

### Verify a URL with an Invalid Setting

!!! Example
    ```bash title="Verify Malformed URL"
    shoutrrr verify "discord://TOKEN@abc"
    ```

    ```text title="Expected Output"
    shoutrrr: invalid service URL: discord: setting config URL: invalid webhook ID
    ```
<!-- markdownlint-restore -->
