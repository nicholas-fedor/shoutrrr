<!-- markdownlint-disable -->
<div align="center">

<a href="https://github.com/nicholas-fedor/shoutrrr">
    <img src="https://raw.githubusercontent.com/nicholas-fedor/shoutrrr/refs/heads/main/docs/assets/media/shoutrrr-logotype.svg" width="450" />
</a>

# Shoutrrr

A notification library for gophers and their furry friends.<br />
Heavily inspired by <a href="https://github.com/caronc/apprise">caronc/apprise</a>.

[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/nicholas-fedor/shoutrrr/badge)](https://scorecard.dev/viewer/?uri=github.com/nicholas-fedor/shoutrrr)
[![codecov](https://codecov.io/gh/nicholas-fedor/shoutrrr/branch/main/graph/badge.svg)](https://codecov.io/gh/nicholas-fedor/shoutrrr)
[![github code size in bytes](https://img.shields.io/github/languages/code-size/nicholas-fedor/shoutrrr.svg?style=flat-square)](https://github.com/nicholas-fedor/shoutrrr)
[![Pulls from DockerHub](https://img.shields.io/docker/pulls/nickfedor/shoutrrr.svg)](https://hub.docker.com/r/nickfedor/shoutrrr)
[![go.dev reference](https://img.shields.io/badge/go.dev-reference-007d9c?logo=go&logoColor=white&style=flat-square)](https://pkg.go.dev/github.com/nicholas-fedor/shoutrrr)
[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/nicholas-fedor/shoutrrr)<!-- ALL-CONTRIBUTORS-BADGE:START - Do not remove or modify this section -->
[![All Contributors](https://img.shields.io/badge/all_contributors-23-orange.svg?style=flat-square)](#contributors-)
<!-- ALL-CONTRIBUTORS-BADGE:END -->
[![license](https://img.shields.io/github/license/nicholas-fedor/shoutrrr.svg?style=flat-square)](https://github.com/nicholas-fedor/shoutrrr/blob/main/LICENSE)
</div>
<!-- markdownlint-restore -->

## Table of Contents

- [Full Documentation](#full-documentation)
- [Installation](#installation)
  - [From Source](#from-source)
  - [Binaries](#binaries)
  - [Container Images](#container-images)
  - [Go Package](#go-package)
    - [Minimum Supported Version Policy](#minimum-supported-version-policy)
  - [GitHub Action](#github-action)
- [Usage](#usage)
  - [CLI](#cli)
  - [Go Package Usage](#go-package-usage)
  - [Docker](#docker)
  - [GitHub Action Usage](#github-action-usage)
  - [Use as a Package](#use-as-a-package)
    - [Option 1 - Using the direct send command](#option-1---using-the-direct-send-command)
    - [Option 2 - Using a sender](#option-2---using-a-sender)
      - [Single URL](#single-url)
      - [Multiple URLs](#multiple-urls)
      - [Custom HTTP Client and DialContext (SSRF / Egress Control)](#custom-http-client-and-dialcontext-ssrf--egress-control)
      - [Message Levels](#message-levels)
      - [Per-Target Errors](#per-target-errors)
      - [Context Propagation](#context-propagation)
      - [Format Conversion](#format-conversion)
  - [Use Through the CLI](#use-through-the-cli)
  - [Use as a GitHub Action](#use-as-a-github-action)
- [Supported Services](#supported-services)
  - [Service Discovery](#service-discovery)
- [Contributors ✨](#contributors-)
- [Used By](#used-by)
- [Related Projects](#related-projects)

## Full Documentation

Visit the project's [GitHub Page](https://shoutrrr.nickfedor.com) for full documentation.

## Installation

### From Source

```bash
go install github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr@latest
```

### Binaries

Install the latest release binary to `$HOME/go/bin` (ensure it's in your `PATH`).

- **Windows (amd64):**

  ```powershell
  New-Item -ItemType Directory -Path $HOME\go\bin -Force | Out-Null; iwr (iwr https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | ConvertFrom-Json).assets.where({$_.name -like "*windows_amd64*.zip"}).browser_download_url -OutFile shoutrrr.zip; Add-Type -AssemblyName System.IO.Compression.FileSystem; ($z=[System.IO.Compression.ZipFile]::OpenRead("$PWD\shoutrrr.zip")).Entries | ? {$_.Name -eq 'shoutrrr.exe'} | % {[System.IO.Compression.ZipFileExtensions]::ExtractToFile($_, "$HOME\go\bin\$($_.Name)", $true)}; $z.Dispose(); rm shoutrrr.zip; if (Test-Path "$HOME\go\bin\shoutrrr.exe") { Write-Host "Successfully installed shoutrrr.exe to $HOME\go\bin" } else { Write-Host "Failed to install shoutrrr.exe" }
  ```

- **Linux (amd64):**

  ```bash
   mkdir -p $HOME/go/bin && curl -L $(curl -s https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | grep -o 'https://[^"]*linux_amd64[^"]*\.tar\.gz"' | grep -o 'https://[^"]*' | head -n1) | tar -xz -C $HOME/go/bin shoutrrr
  ```

- **macOS (amd64):**

  ```bash
   mkdir -p $HOME/go/bin && curl -L $(curl -s https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | grep -o 'https://[^"]*macOS_amd64[^"]*\.tar\.gz"' | grep -o 'https://[^"]*' | head -n1) | tar -xz -C $HOME/go/bin shoutrrr
  ```

> [!Note]
> Visit the [releases page](https://github.com/nicholas-fedor/shoutrrr/releases) for other architectures (e.g., arm, arm64, i386, riscv64).

### Container Images

- **[Docker Hub](https://hub.docker.com/r/nickfedor/shoutrrr):**

  ```bash
  docker pull nickfedor/shoutrrr:latest
  ```

- **[GHCR](https://github.com/users/nicholas-fedor/packages/container/package/shoutrrr):**

  ```bash
  docker pull ghcr.io/nicholas-fedor/shoutrrr:latest
  ```

> [!Note]
> Tags: `latest` (stable), `X.Y.Z` (specific version, e.g., `0.21.2`), `X.Y` and `X` (latest release of a minor or major), `nightly` (development), platform-specific (e.g., `amd64-latest`, `amd64-nightly`).

### Go Package

```bash
go get github.com/nicholas-fedor/shoutrrr@latest
```

#### Minimum Supported Version Policy

Projects importing Shoutrrr are expected to follow the latest Go minor and/or patch semantic version; ergo, Shoutrrr follows the latest minor Go version, i.e. 1.27.

### GitHub Action

```yaml
- name: Shoutrrr
  uses: nicholas-fedor/shoutrrr-action@v1
  with:
    url: ${{ secrets.SHOUTRRR_URL }}
    title: Deployed ${{ github.sha }}
    message: See changes at ${{ github.event.compare }}.
```

## Usage

The examples send to a Slack webhook, and some also send to a Discord webhook.
Replace the following:

- `WEBHOOK_TOKEN`: the part of the Slack webhook URL after `/services/`, with each slash replaced by a hyphen
- `TOKEN`: the token of the Discord webhook
- `WEBHOOK_ID`: the ID of the Discord webhook

The [services overview](https://shoutrrr.nickfedor.com/latest/services/overview/) links each service's page, which shows where to find these values.

### CLI

```bash
shoutrrr send --url "slack://hook:WEBHOOK_TOKEN@webhook" --message "Hello, Slack!"
```

### Go Package Usage

```go
import "github.com/nicholas-fedor/shoutrrr"

err := shoutrrr.Send("slack://hook:WEBHOOK_TOKEN@webhook", "Hello, Slack!")
if err != nil {
    // Handle the error
}
```

### Docker

```bash
docker run --rm nickfedor/shoutrrr:latest send --url "slack://hook:WEBHOOK_TOKEN@webhook" --message "Hello, Slack!"
```

### GitHub Action Usage

See installation example [above](#github-action).

### Use as a Package

#### Option 1 - Using the direct send command

```go
url := "slack://hook:WEBHOOK_TOKEN@webhook"
err := shoutrrr.Send(url, "Hello world (or slack channel) !")
```

To pass parameters such as a title, or to cancel the send, use `shoutrrr.SendContext`:

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

params := types.Params{}
params.SetTitle("Alert")
err := shoutrrr.SendContext(ctx, url, "Hello world (or slack channel) !", &params)
```

#### Option 2 - Using a sender

##### Single URL

```go
url := "slack://hook:WEBHOOK_TOKEN@webhook"
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, url)
if err != nil {
    log.Fatal(err)
}
params := types.Params{}
for i, err := range sender.Send("Hello world (or slack channel) !", &params) { // one entry per URL, nil on success
    if err != nil {
        log.Printf("failed to send to URL %d: %v", i, err)
    }
}
```

##### Multiple URLs

```go
urls := []string{
    "slack://hook:WEBHOOK_TOKEN@webhook",
    "discord://TOKEN@WEBHOOK_ID",
}
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, urls...)
if err != nil {
    log.Fatal(err)
}
params := types.Params{}
for i, err := range sender.Send("Hello world (or slack channel) !", &params) { // one entry per URL, nil on success
    if err != nil {
        log.Printf("failed to send to URL %d: %v", i, err)
    }
}
```

##### Custom HTTP Client and DialContext (SSRF / Egress Control)

`shoutrrr.Send` and `shoutrrr.SendContext` cannot take these options. Use `NewSenderWithOptions` (or `CreateSenderWithOptions`).

```go
import (
    "context"
    "crypto/tls"
    "fmt"
    "log"
    "net"
    "net/http"

    "github.com/nicholas-fedor/shoutrrr"
    "github.com/nicholas-fedor/shoutrrr/pkg/types"
)

dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
    host, port, err := net.SplitHostPort(addr)
    if err != nil {
        return nil, err
    }
    ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
    if err != nil {
        return nil, err
    }
    d := &net.Dialer{}
    for _, ip := range ips {
        if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() {
            continue
        }
        conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
        if err == nil {
            return conn, nil
        }
    }
    return nil, &net.OpError{Op: "dial", Net: network, Err: fmt.Errorf("destination blocked by egress policy")}
}

customClient := &http.Client{
    Transport: &http.Transport{
        DialContext:     dial,
        TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
    },
}

sender, err := shoutrrr.NewSenderWithOptions(
    nil,
    types.SenderOptions{HTTPClient: customClient, DialContext: dial},
    "discord://TOKEN@WEBHOOK_ID",
)
if err != nil {
    log.Fatal(err)
}
sender.Send("Hello with custom egress!", nil)
```

##### Message Levels

Services that support severity or priority can receive a semantic level through the `level` param.

Shoutrrr defines five levels: `Unknown`, `Debug`, `Info`, `Warning`, and `Error`. The default is `Info`.

```go
params := types.Params{}
params.SetLevel(types.Warning)
params.SetTitle("Disk usage high")

errs := sender.Send("Root partition at 92%", &params)
```

Services that implement `types.RichSender` (such as Discord) receive the full `[]types.MessageItem` slice when using `SendItems`, preserving level, fields, and file attachments.

Services that do not implement `RichSender` fall back to plain text automatically.

##### Per-Target Errors

`Sender.Send`, `*ServiceRouter.SendItems`, and their `Context` variants return one result per configured URL, including duplicate URLs, in the order the URLs were given, and the result is `nil` when that send succeeded. `*ServiceRouter.SendAsync` reports one result per configured URL in the order the sends finish. A failed send is a `*types.TargetError`, or wraps one, so use `errors.As` to get it. Its `URL` field holds the service ID (such as `discord`), never the service URL, and its `Index` field holds the URL's position. It supports `errors.Unwrap` and `errors.Is`. Creating a sender and locating a service return ordinary wrapped errors:

```go
errs := sender.Send("deploy complete", nil)
for i, err := range errs {
    if err == nil {
        continue
    }
    var targetErr *types.TargetError
    if errors.As(err, &targetErr) {
        log.Printf("failed to send to URL %d (%s): %v", i, targetErr.URL, targetErr.Err)
    }
}
```

##### Context Propagation

`shoutrrr.SendContext`, `*ServiceRouter.SendContext`, and `*ServiceRouter.SendItemsContext` take a caller context. Services that implement `types.ContextSender` or `types.ContextAttachmentSender` receive a context derived from it with the service's send budget, so cancellation and deadlines stop their requests. For other services, the call returns when the context ends, and the service's error reports the context's error.

##### Format Conversion

```go
import "github.com/nicholas-fedor/shoutrrr/pkg/format"

body, err := format.ConvertFormat("Hello **world**", "markdown", "text")
```

Supported conversions: `text` ↔ `markdown` ↔ `html`.

### Use Through the CLI

```bash
shoutrrr send [FLAGS] [URL] [MESSAGE]
```

### Use as a GitHub Action

You can also use Shoutrrr in a GitHub Actions workflow.

```yaml
name: Deploy
on:
  push:
    branches:
      - main

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - [Your other workflow steps]

      - name: Shoutrrr
        uses: nicholas-fedor/shoutrrr-action@v0.0.11
        with:
          url: ${{ secrets.SHOUTRRR_URL }}
          title: Deployed ${{ github.sha }}
          message: See changes at ${{ github.event.compare }}.
```

## Supported Services

| Service        | Description                             |
|----------------|-----------------------------------------|
| Bark           | iOS push notifications                  |
| Discord        | Discord webhooks                        |
| Faraz SMS      | Faraz SMS notifications                 |
| Fluxer         | Fluxer webhooks                         |
| Generic        | Custom HTTP webhooks                    |
| Google Chat    | Google Chat webhooks                    |
| Gotify         | Gotify push notifications               |
| Healthchecks   | Healthchecks heartbeat pings            |
| Home Assistant | Home Assistant REST notifications       |
| IFTTT          | IFTTT webhooks                          |
| Join           | Join push notifications                 |
| Lark           | Lark (Feishu) webhooks                  |
| Logger         | Local logging (for testing)             |
| Matrix         | Matrix rooms                            |
| Mattermost     | Mattermost webhooks                     |
| MQTT           | MQTT message broker                     |
| Notifiarr      | Notifiarr message forwarding            |
| Ntfy           | Ntfy push notifications                 |
| Opsgenie       | Opsgenie alerts                         |
| PagerDuty      | PagerDuty incident notifications        |
| Pushbullet     | Pushbullet push notifications           |
| Pushover       | Pushover push notifications             |
| Rocket.Chat    | Rocket.Chat webhooks                    |
| Signal         | Signal messages via signal-cli-rest-api |
| Signalgrid     | Signalgrid push notifications           |
| Slack          | Slack webhooks or Bot API               |
| SMTP           | Email notifications                     |
| Teams          | Microsoft Teams webhooks                |
| Telegram       | Telegram bots                           |
| Twilio         | Twilio SMS notifications                |
| Watchgoose     | Watchgoose heartbeat pings              |
| WeCom          | WeCom (WeChat Work) webhook bots        |
| XMPP           | XMPP chat and MUC notifications         |
| Zulip          | Zulip chat                              |

### Service Discovery

Use `services.SupportedSchemas()` and `services.SupportsSchema(schema)` to enumerate or check available notification services without constructing a router:

```go
import "github.com/nicholas-fedor/shoutrrr/pkg/services"

for _, schema := range services.SupportedSchemas() {
    fmt.Println(schema)
}

if services.SupportsSchema("discord") {
    // ...
}
```

## Contributors ✨

Thanks goes to these wonderful people ([emoji key](https://allcontributors.org/docs/en/emoji-key)):

<!-- markdownlint-disable -->
<!-- ALL-CONTRIBUTORS-LIST:START - Do not remove or modify this section -->
<!-- prettier-ignore-start -->
<!-- markdownlint-disable -->
<table>
  <tbody>
    <tr>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/nicholas-fedor"><img src="https://avatars2.githubusercontent.com/u/71477161?v=4?s=100" width="100px;" alt="Nicholas Fedor"/><br /><sub><b>Nicholas Fedor</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=nicholas-fedor" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=nicholas-fedor" title="Documentation">📖</a> <a href="#maintenance-nicholas-fedor" title="Maintenance">🚧</a> <a href="https://github.com/nicholas-fedor/shoutrrr/pulls?q=is%3Apr+reviewed-by%3Anicholas-fedor" title="Reviewed Pull Requests">👀</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/amirschnell"><img src="https://avatars3.githubusercontent.com/u/9380508?v=4?s=100" width="100px;" alt="Amir Schnell"/><br /><sub><b>Amir Schnell</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=amirschnell" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://piksel.se"><img src="https://avatars2.githubusercontent.com/u/807383?v=4?s=100" width="100px;" alt="nils måsén"/><br /><sub><b>nils måsén</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=piksel" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=piksel" title="Documentation">📖</a> <a href="#maintenance-piksel" title="Maintenance">🚧</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/lukapeschke"><img src="https://avatars1.githubusercontent.com/u/17085536?v=4?s=100" width="100px;" alt="Luka Peschke"/><br /><sub><b>Luka Peschke</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=lukapeschke" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=lukapeschke" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/MrLuje"><img src="https://avatars0.githubusercontent.com/u/632075?v=4?s=100" width="100px;" alt="MrLuje"/><br /><sub><b>MrLuje</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=MrLuje" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=MrLuje" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="http://simme.dev"><img src="https://avatars0.githubusercontent.com/u/1596025?v=4?s=100" width="100px;" alt="Simon Aronsson"/><br /><sub><b>Simon Aronsson</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=simskij" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=simskij" title="Documentation">📖</a> <a href="#maintenance-simskij" title="Maintenance">🚧</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://arnested.dk"><img src="https://avatars2.githubusercontent.com/u/190005?v=4?s=100" width="100px;" alt="Arne Jørgensen"/><br /><sub><b>Arne Jørgensen</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=arnested" title="Documentation">📖</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=arnested" title="Code">💻</a></td>
    </tr>
    <tr>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/atighineanu"><img src="https://avatars1.githubusercontent.com/u/27206712?v=4?s=100" width="100px;" alt="Alexei Tighineanu"/><br /><sub><b>Alexei Tighineanu</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=atighineanu" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/ellisab"><img src="https://avatars2.githubusercontent.com/u/1402047?v=4?s=100" width="100px;" alt="Alexandru Bonini"/><br /><sub><b>Alexandru Bonini</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=ellisab" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://senan.xyz"><img src="https://avatars0.githubusercontent.com/u/6832539?v=4?s=100" width="100px;" alt="Senan Kelly"/><br /><sub><b>Senan Kelly</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=sentriz" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/JonasPf"><img src="https://avatars.githubusercontent.com/u/2216775?v=4?s=100" width="100px;" alt="JonasPf"/><br /><sub><b>JonasPf</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=JonasPf" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/claycooper"><img src="https://avatars.githubusercontent.com/u/3612906?v=4?s=100" width="100px;" alt="claycooper"/><br /><sub><b>claycooper</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=claycooper" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="http://ko-fi.com/disyer"><img src="https://avatars.githubusercontent.com/u/16326697?v=4?s=100" width="100px;" alt="Derzsi Dániel"/><br /><sub><b>Derzsi Dániel</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=darktohka" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://josephkav.io"><img src="https://avatars.githubusercontent.com/u/4267227?v=4?s=100" width="100px;" alt="Joseph Kavanagh"/><br /><sub><b>Joseph Kavanagh</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=JosephKav" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/issues?q=author%3AJosephKav" title="Bug reports">🐛</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=JosephKav" title="Tests">⚠️</a></td>
    </tr>
    <tr>
      <td align="center" valign="top" width="14.28%"><a href="https://ring0.lol"><img src="https://avatars.githubusercontent.com/u/1893909?v=4?s=100" width="100px;" alt="Justin Steven"/><br /><sub><b>Justin Steven</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/issues?q=author%3Ajustinsteven" title="Bug reports">🐛</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/serverleader"><img src="https://avatars.githubusercontent.com/u/34089?v=4?s=100" width="100px;" alt="Carlos Savcic"/><br /><sub><b>Carlos Savcic</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=serverleader" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=serverleader" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/PythonGermany"><img src="https://avatars.githubusercontent.com/u/97847597?v=4?s=100" width="100px;" alt="PythonGermany"/><br /><sub><b>PythonGermany</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=PythonGermany" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/noelob"><img src="https://avatars.githubusercontent.com/u/643338?v=4?s=100" width="100px;" alt="Noel O'Brien"/><br /><sub><b>Noel O'Brien</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=noelob" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=noelob" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://caleblemoine.dev"><img src="https://avatars.githubusercontent.com/u/21261388?v=4?s=100" width="100px;" alt="Caleb Lemoine"/><br /><sub><b>Caleb Lemoine</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=circa10a" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=circa10a" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="http://hieddie.org"><img src="https://avatars.githubusercontent.com/u/205121303?v=4?s=100" width="100px;" alt="Eddie 'Sergeant' M"/><br /><sub><b>Eddie 'Sergeant' M</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=sgtM-devs" title="Documentation">📖</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://evcc.io"><img src="https://avatars.githubusercontent.com/u/184815?v=4?s=100" width="100px;" alt="andig"/><br /><sub><b>andig</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/issues?q=author%3Aandig" title="Bug reports">🐛</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=andig" title="Code">💻</a></td>
    </tr>
    <tr>
      <td align="center" valign="top" width="14.28%"><a href="https://github.com/schnoellm"><img src="https://avatars.githubusercontent.com/u/15618065?v=4?s=100" width="100px;" alt="schnoellm"/><br /><sub><b>schnoellm</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=schnoellm" title="Code">💻</a></td>
      <td align="center" valign="top" width="14.28%"><a href="https://signalgrid.co"><img src="https://avatars.githubusercontent.com/u/252333881?v=4?s=100" width="100px;" alt="Signalgrid"/><br /><sub><b>Signalgrid</b></sub></a><br /><a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=signalgridco" title="Code">💻</a> <a href="https://github.com/nicholas-fedor/shoutrrr/commits?author=signalgridco" title="Tests">⚠️</a></td>
    </tr>
  </tbody>
</table>

<!-- markdownlint-restore -->
<!-- prettier-ignore-end -->

<!-- ALL-CONTRIBUTORS-LIST:END -->
<!-- markdownlint-restore -->

This project follows the [all-contributors](https://github.com/all-contributors/all-contributors) specification. Contributions of any kind welcome!

## Used By

- [Watchtower](https://github.com/nicholas-fedor/watchtower) - Automates Docker container image updates.
- [Beszel](https://github.com/henrygd/beszel) - Lightweight server monitoring with historical data, Docker stats, and alerts.
- [Arcane](https://github.com/getarcaneapp/arcane) - A modern web interface for managing Docker.
- [Scrutiny](https://github.com/AnalogJ/scrutiny) - Hard drive S.M.A.R.T. monitoring with historical trends and real-world failure thresholds.
- [Backrest](https://github.com/garethgeorge/backrest) - A web interface and orchestrator for restic backups.
- [HomeBox](https://github.com/sysadminsmedia/homebox) - An inventory and organization system for the home.
- [evcc](https://github.com/evcc-io/evcc) - An electric vehicle charge controller that charges from solar power.

[See every project that uses Shoutrrr](https://shoutrrr.nickfedor.com/latest/used-by/).

## Related Projects

- [Shoutrrr GitHub Action](https://github.com/nicholas-fedor/shoutrrr-action) - Notifications using Shoutrrr in GitHub Actions.
