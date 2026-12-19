# Healthchecks End-to-End Tests

This directory contains end-to-end tests for the Healthchecks notification service.
The tests send real pings to a local Healthchecks container.
They read each ping back through the Healthchecks Management API.

## Overview

`setup.sh` starts Healthchecks, creates a project, and writes the project's keys to `.env`.
Each test creates its own check through the Management API and deletes it when it ends.

## Test Coverage

- Every ping state, with the title and message as the ping's log
- Run IDs
- A ping without a log
- A check UUID in upper case
- A check named by ping key and slug
- A check created by its first ping (`create=yes`)
- Refused pings: unknown check, missing base path
- A message longer than the server stores

## Setup Requirements

- Go 1.27+
- Docker and Docker Compose
- curl
- Linux OS

### Quick Start

```bash
cd testing/e2e/healthchecks
./setup.sh setup-all
go test -count=1 -v .
```

The `-count=1` flag turns off Go's test cache.
Without it, a second run prints the earlier result and sends no pings.

To stop the server:

```bash
./setup.sh stop-server
```

The server keeps its database inside the container.
Stopping it removes every check.
Run `setup-all` again before the next test run.

To publish the server on another port, set `HEALTHCHECKS_PORT` for `setup.sh`:

```bash
HEALTHCHECKS_PORT=8017 ./setup.sh setup-all
```

## Environment

`setup.sh` writes `.env`:

```bash
SHOUTRRR_HEALTHCHECKS_API_URL=http://localhost:8000/api/v3
SHOUTRRR_HEALTHCHECKS_API_KEY=API_KEY
SHOUTRRR_HEALTHCHECKS_PING_KEY=PING_KEY
```

| Variable                         | Value                                       |
|----------------------------------|---------------------------------------------|
| `SHOUTRRR_HEALTHCHECKS_API_URL`  | The base URL of the Management API.         |
| `SHOUTRRR_HEALTHCHECKS_API_KEY`  | The project's read-write API key.           |
| `SHOUTRRR_HEALTHCHECKS_PING_KEY` | The project's ping key, for the slug tests. |

A variable set in the environment takes precedence over `.env`.
The tests skip when the API URL or key is missing, or when the server does not answer.
They fail when the server answers the API check with any status but 200, such as 401 for an API key left in `.env` from an earlier stack.
