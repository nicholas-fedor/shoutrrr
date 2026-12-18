# Watchgoose End-to-End Tests

This directory contains end-to-end tests for the Watchgoose heartbeat service.
The tests send real pings to Watchgoose.

## Coverage

- **Run Test** (`ping_test.go`): Sends a start ping and an exit status that share a run ID, then a log ping
- **Create Test** (`ping_test.go`): Pings a check by ping key and slug with `create=yes`, which creates the check when it is missing

## Setup

1. Create a [Watchgoose account](https://watchgoose.com) and a check for the tests.
2. Copy the UUID from the check's ping URL.
3. For the create test, copy the ping key from the project's settings.

The tests send no failed ping.
One would put the check in the down state and alert the check's integrations.

### Environment variables

Create `testing/e2e/watchgoose/.env`:

```bash
SHOUTRRR_WATCHGOOSE_URL=watchgoose://CHECK_UUID
SHOUTRRR_WATCHGOOSE_CREATE_URL=watchgoose://PING_KEY/shoutrrr-e2e?create=yes
```

Replace the following:

- `CHECK_UUID`: the UUID of the check for the tests
- `PING_KEY`: the ping key of the check's project

Never commit real credentials. `.env` is gitignored.

Or set the variables inline:

```bash
SHOUTRRR_WATCHGOOSE_URL='watchgoose://CHECK_UUID' \
  go test -count=1 -v ./testing/e2e/watchgoose/
```

`-count=1` keeps Go from replaying a cached result.
Every run then sends its pings.

Each test skips when its variable is unset.
A variable set in the environment takes precedence over the `.env` file.

## Rate Limit

Watchgoose asks for no more than 5 pings a minute to one check.
The run test sends 3 pings.
Wait a minute between runs.
