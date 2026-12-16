# Help

## Overview

The `help` command prints the help of the Shoutrrr CLI, or of the command it names, such as `shoutrrr help send`.

## Usage

```bash title="Help Command Syntax"
shoutrrr help [COMMAND]
```

| Flag            | Description                                               |
|-----------------|-----------------------------------------------------------|
| `-h, --help`    | Displays help for the Shoutrrr CLI or a specific command. |
| `-v, --version` | Displays the Shoutrrr version information.                |

## Example

<!-- markdownlint-disable -->
!!! Example
    ```bash title="General Help Command"
    shoutrrr help
    ```

    ```text title="Expected Output"
    Shoutrrr sends notifications to about 30 services, such as Discord,
    Slack, Telegram, ntfy, Gotify, and SMTP email. Each service is addressed with
    one URL that holds its settings, such as discord://TOKEN@WEBHOOK_ID.

    Usage:
      shoutrrr [flags]
      shoutrrr [command]

    Examples:
      # Send a notification.
      shoutrrr send "discord://TOKEN@WEBHOOK_ID" "Backup finished"

      # Build a URL by answering prompts.
      shoutrrr generate ntfy

      # List the settings of a service.
      shoutrrr docs telegram

    Available Commands:
      completion  Generate the autocompletion script for the specified shell
      docs        Print the settings each service's URL takes
      generate    Build a service URL by answering prompts
      help        Help about any command
      send        Send a notification to one or more service URLs
      verify      Check a service URL and print its configuration
      version     Print the version

    Flags:
      -h, --help[=true|false]      help for shoutrrr
      -v, --version[=true|false]   version for shoutrrr

    Use "shoutrrr [command] --help" for more information about a command.
    ```
<!-- markdownlint-restore -->
