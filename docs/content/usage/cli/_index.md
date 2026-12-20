---
title: "CLI"
weight: 1
---

The Shoutrrr CLI sends notifications from the command line.
It also builds service URLs with `generate`, checks them with `verify`, and lists each service's settings with `docs`.

```bash {filename="Shoutrrr run without arguments"}
shoutrrr
```

```text {filename="Expected Output"}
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

## Environment Variables

The `send`, `verify` and `generate` commands read any flag that is not given on the command line from an environment
variable. The variable name is `SHOUTRRR_` followed by the flag name in upper case, with dashes replaced by underscores.

| Variable                  | Flag               | Commands             |
|---------------------------|--------------------|----------------------|
| `SHOUTRRR_URL`            | `--url`            | `send`, `verify`     |
| `SHOUTRRR_MESSAGE`        | `--message`        | `send`               |
| `SHOUTRRR_TITLE`          | `--title`          | `send`               |
| `SHOUTRRR_VERBOSE`        | `--verbose`        | `send`               |
| `SHOUTRRR_SERVICE`        | `--service`        | `generate`           |
| `SHOUTRRR_GENERATOR`      | `--generator`      | `generate`           |
| `SHOUTRRR_PROPERTY`       | `--property`       | `generate`           |
| `SHOUTRRR_SHOW_SENSITIVE` | `--show-sensitive` | `generate`, `verify` |

- A flag or positional argument takes precedence over its environment variable.
- An empty variable counts as unset.
- Positional arguments fill only flags that were not given on the command line.
- A flag that accepts several values, such as `--url` or `--property`, takes a single value from its variable.
- When the URL comes from `SHOUTRRR_URL` and no message is given, `send` reads the message from stdin.

## Output

- Results go to stdout. These are the URL that `generate` builds, the settings that `verify` and `docs` print, and the version.
- Prompts, progress, warnings, and errors go to stderr.
- An error is printed once, as `shoutrrr: ` followed by the reason. A usage error also names the help to read.

## Exit Codes

| Code  | Meaning                                                                                           |
|-------|---------------------------------------------------------------------------------------------------|
| `0`   | The command succeeded.                                                                            |
| `64`  | The arguments, flags, or environment variables were wrong, such as a missing URL or unknown flag. |
| `69`  | A service did not deliver the notification or a generator could not build the URL.                |
| `70`  | An error the command did not expect.                                                              |
| `78`  | A service URL names no service or holds a setting its service rejects.                            |
| `130` | The command stopped at Ctrl-C or SIGTERM.                                                         |
