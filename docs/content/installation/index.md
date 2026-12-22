---
title: "Installation"
weight: 2
sidebar:
  hide: true
---

## Overview

Shoutrrr is available via source code, released binaries, container images, and a GitHub Action.

## Build and Install from Source

```bash {filename="Install from Source"}
go install github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr@latest
```

## GitHub Release Binary Installation

The following scripts install the latest release binary to the user's `$HOME/go/bin` directory. Ensure this directory is in your `PATH` to enable execution without specifying the full binary path.
{{< tabs >}}

{{< tab name="Windows (amd64)" >}}

```powershell {filename="Windows (amd64) Installation"}
New-Item -ItemType Directory -Path $HOME\go\bin -Force | Out-Null; iwr (iwr https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | ConvertFrom-Json).assets.where({$_.name -like "*windows_amd64*.zip"}).browser_download_url -OutFile shoutrrr.zip; Add-Type -AssemblyName System.IO.Compression.FileSystem; ($z=[System.IO.Compression.ZipFile]::OpenRead("$PWD\shoutrrr.zip")).Entries | ? {$_.Name -eq 'shoutrrr.exe'} | % {[System.IO.Compression.ZipFileExtensions]::ExtractToFile($_, "$HOME\go\bin\$($_.Name)", $true)}; $z.Dispose(); rm shoutrrr.zip; if (Test-Path "$HOME\go\bin\shoutrrr.exe") { Write-Host "Successfully installed shoutrrr.exe to $HOME\go\bin" } else { Write-Host "Failed to install shoutrrr.exe" }
```

{{< /tab >}}

{{< tab name="Linux (amd64)" >}}

```bash {filename="Linux (amd64) Installation"}
mkdir -p $HOME/go/bin && curl -L $(curl -s https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | grep -o 'https://[^"]*linux_amd64[^"]*\.tar\.gz"' | grep -o 'https://[^"]*' | head -n1) | tar -xz -C $HOME/go/bin shoutrrr
```

{{< /tab >}}

{{< tab name="macOS (amd64)" >}}

```bash {filename="macOS (amd64) Installation"}
mkdir -p $HOME/go/bin && curl -L $(curl -s https://api.github.com/repos/nicholas-fedor/shoutrrr/releases/latest | grep -o 'https://[^"]*macOS_amd64[^"]*\.tar\.gz"' | grep -o 'https://[^"]*' | head -n1) | tar -xz -C $HOME/go/bin shoutrrr
```

{{< /tab >}}

{{< /tabs >}}

> [!NOTE]
> Review the [release page](https://github.com/nicholas-fedor/shoutrrr/releases) for additional architectures (e.g., arm, arm64, i386, riscv64).

## Container Images

Shoutrrr provides lightweight Docker images built from `scratch`, containing only the static binary, CA certificates, timezone data, and license files.
They support multiple architectures (amd64, arm64, arm/v6, i386, riscv64).
Images are available on Docker Hub and GitHub Container Registry (GHCR).
{{< tabs >}}

{{< tab name="Docker Hub" >}}

```bash {filename="Pull from Docker Hub"}
docker pull nickfedor/shoutrrr:latest
```

- **Repository**: <https://hub.docker.com/r/nickfedor/shoutrrr>
- **Image Reference**: `nickfedor/shoutrrr`
- **Tags**: `latest`, `X.Y.Z` (e.g., `0.21.2`), `X.Y`, `X`, `nightly`, platform-specific (e.g., `amd64-latest`, `amd64-nightly`)

{{< /tab >}}

{{< tab name="GitHub Container Registry" >}}

```bash {filename="Pull from GHCR"}
docker pull ghcr.io/nicholas-fedor/shoutrrr:latest
```

- **Repository**: <https://github.com/nicholas-fedor/shoutrrr/pkgs/container/shoutrrr>
- **Image Reference**: `ghcr.io/nicholas-fedor/shoutrrr`
- **Tags**: `latest`, `X.Y.Z` (e.g., `0.21.2`), `X.Y`, `X`, `nightly`, platform-specific (e.g., `arm64v8-latest`, `arm64v8-nightly`)

{{< /tab >}}

{{< /tabs >}}

> [!NOTE]
> Use `latest` for the latest stable release, versioned tags (e.g., `0.21.2`, or `0.21` for the latest patch of a minor) for specific releases, or `nightly` for a rolling release image. Platform-specific tags are available for targeted deployments.

## Go Package

Add Shoutrrr to your Go project using:

```bash {filename="Add Go Package"}
go get github.com/nicholas-fedor/shoutrrr@latest
```

### Minimum Supported Version Policy

Projects importing Shoutrrr are expected to follow the latest Go minor and/or patch semantic version; ergo, Shoutrrr follows the latest minor Go version, i.e. 1.27.

## GitHub Action

Use Shoutrrr in GitHub workflows to send notifications.

```yaml {filename="Example GitHub Workflow with Shoutrrr"}
name: Deploy
on:
  push:
    branches:
      - main

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - name: Some other steps needed for deploying
        run: ...
      - name: Shoutrrr
        uses: nicholas-fedor/shoutrrr-action@v1
        with:
          url: ${{ secrets.SHOUTRRR_URL }}
          title: Deployed ${{ github.sha }}
          message: See changes at ${{ github.event.compare }}.
```

> [!NOTE]
> Pin the action to a specific SHA or version tag (e.g., `@v1`) and manage updates with Dependabot or Renovate for stability.
