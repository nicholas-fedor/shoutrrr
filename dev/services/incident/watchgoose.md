# Watchgoose

Upstream docs: <https://watchgoose.com/docs/http_api/>

[Watchgoose](https://watchgoose.com) monitors cron jobs, backups, and other scheduled work.
A job pings its check.
Watchgoose alerts you when a ping is late or reports a failure.
Each message Shoutrrr sends is one ping.

## URL Format

{{< callout type="info" >}}
watchgoose://__`CHECK_UUID`__[?state=__`STATE`__][&rid=__`RUN_ID`__][&title=__`TITLE`__]
{{< /callout >}}

{{< callout type="info" >}}
watchgoose://__`PING_KEY`__/__`SLUG`__[?state=__`STATE`__][&create=Yes][&rid=__`RUN_ID`__][&title=__`TITLE`__]
{{< /callout >}}

### URL Fields

* __Key__ - Check UUID, or the project's ping key before a check slug (__Required__)
<br>URL part: Host
* __Slug__ - Check slug, after a ping key
  Default: *empty*
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __create__ - Create the check on its first ping (ping key URLs only)
  Default: ❌ `No`

* __rid__ - Run ID, a UUID that pairs a start ping with the ping that ends the run
  Default: *empty*

* __state__ - Ping state: success (the default), start, fail, log, or an exit status from 0 to 255
  Default: *empty*

* __title__ - Title, sent as the first line of the ping's log
  Default: *empty*


## Getting Started

1. Create a [Watchgoose account](https://watchgoose.com) and a check.
2. Copy the check's ping URL, which ends with the check's UUID.
3. Use that UUID as the host of the service URL.

```uri {filename="Ping a check"}
watchgoose://CHECK_UUID
```

## Ping Keys and Slugs

A service URL can also name its check by the project's ping key and the check's slug.
The ping key is in the project's settings.
Every check of the project shares it.
The slug is a short name you choose for the check.
It holds lower-case letters, digits, hyphens, and underscores.

With `create=Yes`, Watchgoose creates a check for a slug it does not know yet, on that slug's first ping.

```uri {filename="Create the check on its first ping"}
watchgoose://PING_KEY/database-backup?create=Yes
```

## States

The `state` key sets what a ping tells Watchgoose.

| State        | Meaning                                                       |
|--------------|---------------------------------------------------------------|
| `success`    | The job finished. This is the default.                        |
| `start`      | The job started. Watchgoose then times the run.               |
| `fail`       | The job failed.                                               |
| `log`        | Adds to the check's log without changing its status.          |
| `0` to `255` | The job's exit status. `0` is a success, any other a failure. |

State names match in any case.

```bash {filename="Report a job's exit status from a shell script"}
shoutrrr send --url "watchgoose://CHECK_UUID?state=start" --message "backup starting"
output=$(run-backup 2>&1)
shoutrrr send --url "watchgoose://CHECK_UUID?state=$?" --message "$output"
```

### Run IDs

When runs of one job can overlap, give the start ping and the ping that ends the run the same `rid`.
Watchgoose then pairs the two and measures the right run time.
A run ID is a UUID you choose, such as one from `uuidgen`.

### Message Level

A sender can set a message level with the `level` param, as `Params.SetLevel` does.
A message at the `Error` level sends a `fail` ping unless the URL or the send params set `state`.
That holds even when they set it to `success`.

## Message

The message is the body of the ping.
Watchgoose keeps it as the ping's log and shows it with the ping's event.
It stores the first 10000 bytes of each ping.
Put what matters first in a long message.
A send with neither a message nor a title sends a ping without a log.

## Errors

A ping that Watchgoose refuses fails the send.
The error names the HTTP status and the reason Watchgoose gives.

| Status | Reason           | Cause                                                  |
|--------|------------------|--------------------------------------------------------|
| 404    | `not found`      | No check has this UUID, or this ping key and slug.     |
| 409    | `ambiguous slug` | Two or more checks of the project share the slug.      |
| 403    |                  | `create=Yes` would pass the account's limit on checks. |

Shoutrrr rejects a service URL or send param that cannot name a ping, before any request.
A state belongs in the `state` key.
A URL with a state after a check UUID, such as `watchgoose://CHECK_UUID/fail`, is rejected too.

> [!NOTE]
> Watchgoose asks for no more than 5 pings a minute to one check.
> Pings past that rate may not be recorded.

