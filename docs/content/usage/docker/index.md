---
title: "Using Shoutrrr as a Docker Container"
linkTitle: "Docker"
weight: 2
---

## Overview

The Shoutrrr Docker image provides a lightweight containerized version of the Shoutrrr CLI.
It supports all architectures (amd64, arm64, arm/v6, i386, riscv64) and is available on Docker Hub (`nickfedor/shoutrrr`) and GHCR (`ghcr.io/nicholas-fedor/shoutrrr`).
The image is built from `scratch` and contains only the static binary, CA certificates, timezone data, and license files.
The licenses of Shoutrrr and the third-party code it includes are in `/usr/share/licenses/shoutrrr/`.
Tags include `latest` (stable production), versioned tags (e.g., `0.21.2`), and `nightly` (rolling release).

## Usage

{{< tabs >}}

{{< tab name="Docker Hub" >}}

```bash {filename="Pull Command Syntax"}
docker pull nickfedor/shoutrrr:latest
```

{{< /tab >}}

{{< tab name="GHCR" >}}

```bash {filename="Pull Command Syntax"}
docker pull ghcr.io/nicholas-fedor/shoutrrr:latest
```

{{< /tab >}}

{{< /tabs >}}

Run Shoutrrr CLI commands inside the container using `docker run`.

The entrypoint is `/shoutrrr`, so commands like `send`, `generate`, `verify` work directly.

| Tag Examples   | Description                               |
|----------------|-------------------------------------------|
| `latest`       | Latest stable release.                    |
| `X.Y.Z`        | Specific version (e.g., `0.21.2`).        |
| `X.Y`, `X`     | Latest release of a minor or major.       |
| `nightly`      | Latest rolling release.                   |
| `amd64-latest` | Platform-specific (e.g., amd64, arm64v8). |

> [!NOTE]
> The image includes CA certificates and timezone data. No volumes are required by default, but mount if needed for custom configs or stdin input. Environment variables can stand in for flags (e.g., `SHOUTRRR_URL` for `--url`).

### Environment Variables

- Use uppercase flag names prefixed with `SHOUTRRR_`, with dashes replaced by underscores (e.g., `SHOUTRRR_MESSAGE` for
  `--message`). A flag given on the command line takes precedence. See the
  [CLI environment variables](../cli/#environment-variables) for the full list.

## Examples

The examples use a Discord webhook and a Slack webhook.
Replace the following:

- `TOKEN`: the token of the Discord webhook
- `WEBHOOK_ID`: the ID of the Discord webhook
- `WEBHOOK_TOKEN`: the part of the Slack webhook URL after `/services/`, with each slash replaced by a hyphen

The [Discord](../../services/chat/discord/) and [Slack](../../guides/slack/) pages show where to find these values.

### Send a Notification

```bash {filename="Send to Discord"}
docker run --rm nickfedor/shoutrrr:latest send --url "discord://TOKEN@WEBHOOK_ID" --message "Hello, Docker!"
```

### Generate a Service URL

```bash {filename="Generate Discord URL"}
docker run --rm -it nickfedor/shoutrrr:latest generate discord
```

```text {filename="Expected Prompt Inputs"}
Generating a URL for discord with the basic generator
Token: TOKEN
WebhookID: WEBHOOK_ID
```

The prompts go to stderr.
The URL goes to stdout with its secrets masked.
Add `--show-sensitive` to print the token.

```text {filename="Expected Output"}
discord://REDACTED@WEBHOOK_ID
```

### Verify a URL

```bash {filename="Verify Slack URL"}
docker run --rm nickfedor/shoutrrr:latest verify --url "slack://hook:WEBHOOK_TOKEN@webhook"
```

```text {filename="Expected Output (abridged)"}
BotName                                Bot name                                                     <Aliases: username>
Channel  webhook                       Channel to send messages to in Cxxxxxxxxxx format            <URL: Host> <Required>
...
```

### Send from Stdin with Environment Variables

```bash {filename="Send with Env Vars and Stdin"}
echo "Message from stdin" | docker run --rm -i -e SHOUTRRR_URL="slack://hook:WEBHOOK_TOKEN@webhook" -e SHOUTRRR_MESSAGE="-" nickfedor/shoutrrr:latest send
```

### Multi-Architecture Pull and Run

```bash {filename="Pull and Run on ARM64"}
docker pull nickfedor/shoutrrr:arm64v8-latest
docker run --rm nickfedor/shoutrrr:arm64v8-latest --version
```

```text {filename="Expected Output"}
shoutrrr version v0.25.1
```

## Notes

- **Multi-Architecture**: Use platform-specific tags (e.g., `arm64v8-latest`) or let Docker select automatically with `latest`.
- **Timeouts**: The default is 10 seconds per service. A longer service timeout, such as SMTP `timeout`, extends that service. The CLI does not set a fixed sender timeout.
- **Volumes**: Mount `/etc/ssl/certs` if custom CA certs are needed. Pass message text through stdin with `-i` and `--message -`.
- **Updates**: Pull latest images regularly. For production, pin to versioned tags.
- **Debugging**: Add `-v` for verbose output in commands.
