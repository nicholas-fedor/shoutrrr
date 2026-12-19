# Fluxer End-to-End Tests

This directory contains end-to-end tests for the Fluxer notification service.
The tests post real messages to a local Fluxer container through a webhook.
They read each message back through the Fluxer API.

## Overview

`setup.sh` starts Fluxer and creates an account, a community, and a webhook.
It writes the webhook's service URL and the account's session to `.env`.
Each test marks its messages with its own name and the time of the run.
It then finds them among the channel's other messages.

## Test Coverage

- A message with and without a title
- A name for the message, from the URL and from params
- A webhook URL that names the API version
- Messages longer than Fluxer takes, split into several messages
- Mentions in the text, which notify no one
- A thread in the webhook's channel
- Refused messages: wrong token, unknown thread, a name that is too long, a wrong base path

## Setup Requirements

- Go 1.27+
- Docker and Docker Compose
- curl
- Linux OS
- 2 GB of free memory for the Fluxer container

### Quick Start

```bash
cd testing/e2e/fluxer
./setup.sh setup-all
go test -count=1 -v .
```

The `-count=1` flag turns off Go's test cache.
Without it, a second run prints the earlier result and posts no messages.

Fluxer allows a webhook 60 messages a minute.
One run posts about 20.
A fourth run within a minute fails with `RATE_LIMITED`.

To stop the instance:

```bash
./setup.sh stop-server
```

Stopping the instance removes its data.
Run `setup-all` again before the next test run.

To publish the instance on another port, set `FLUXER_PORT` for `setup.sh`:

```bash
FLUXER_PORT=8017 ./setup.sh setup-all
```

## Environment

`setup.sh` writes `.env`:

```bash
SHOUTRRR_FLUXER_URL=fluxer://localhost:8080/api/webhooks/WEBHOOK_ID/TOKEN?disabletls=yes
SHOUTRRR_FLUXER_API_URL=http://localhost:8080/api/v1
SHOUTRRR_FLUXER_SESSION=SESSION_TOKEN
SHOUTRRR_FLUXER_CHANNEL_ID=CHANNEL_ID
```

| Variable                     | Value                                                    |
|------------------------------|----------------------------------------------------------|
| `SHOUTRRR_FLUXER_URL`        | The service URL of the webhook.                          |
| `SHOUTRRR_FLUXER_API_URL`    | The base URL of the Fluxer API, with its version.        |
| `SHOUTRRR_FLUXER_SESSION`    | A session token of an account that can read the channel. |
| `SHOUTRRR_FLUXER_CHANNEL_ID` | The ID of the webhook's channel.                         |

A variable set in the environment takes precedence over `.env`.
The tests skip when a variable is missing, or when the instance does not answer.
They fail when the instance answers the API check with any status but 200, such as 401 for a session left in `.env` from an earlier instance.
