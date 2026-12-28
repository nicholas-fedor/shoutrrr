# Healthchecks

Upstream docs: <https://healthchecks.io/docs/http_api/>

[Healthchecks](https://healthchecks.io) monitors cron jobs, backups, and other scheduled work.
A job pings its check.
Healthchecks alerts you when a ping is late or reports a failure.
Each message Shoutrrr sends is one ping.

The service works with [Healthchecks.io](https://healthchecks.io) and with a [self-hosted](https://healthchecks.io/docs/self_hosted/) Healthchecks server.

## URL Format

{{< url-format >}}
healthchecks://__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]/__`CHECK_UUID`__[?state=__`STATE`__][&rid=__`RUN_ID`__][&title=__`TITLE`__]
{{< /url-format >}}

{{< url-format >}}
healthchecks://__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]/__`PING_KEY`__/__`SLUG`__[?state=__`STATE`__][&create=Yes][&rid=__`RUN_ID`__][&title=__`TITLE`__]
{{< /url-format >}}

### URL Fields

* __Host__ - Host of the check's ping URL, such as hc-ping.com, with an optional port (__Required__)
<br>URL part: Host and Port
* __Path__ - Path of the check's ping URL, which ends with the check UUID or with the ping key and the check slug (__Required__)
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __create__ - Create the check on its first ping (ping key URLs only)
  Default: ❌ `No`

* __disabletls__ - Send over HTTP instead of HTTPS
  Default: ❌ `No`

* __rid__ - Run ID, a UUID that pairs a start ping with the ping that ends the run
  Default: *empty*

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __state__ - Ping state: success (the default), start, fail, log, or an exit status from 0 to 255
  Default: *empty*

* __title__ - Title, sent as the first line of the ping's log
  Default: *empty*


## Getting Started

1. Create a check in your Healthchecks project.
2. Copy the check's ping URL, such as `https://hc-ping.com/CHECK_UUID`.
3. Replace `https` with `healthchecks`.

```uri {filename="Ping a check on Healthchecks.io"}
healthchecks://hc-ping.com/CHECK_UUID
```

Leave the state out of the service URL.
A ping URL that ends with a state, such as `/start` or `/fail`, names that state in the [`state`](#states) key instead.
Shoutrrr rejects a service URL with a state after a check UUID.
A state after a slug reads as a slug itself, which Shoutrrr cannot reject.
Every ping of such a URL sends that state.
A state from the `state` key or the message level is added after it, which Healthchecks refuses.

### Self-hosted Servers

A self-hosted server shows its ping URLs with a base path before the check.
The base path is `/ping` unless the server's `PING_ENDPOINT` setting names another.
Keep it in the service URL.

```uri {filename="Ping a check on a self-hosted server"}
healthchecks://hc.example.com/ping/CHECK_UUID
```

A server that is reached over HTTP needs `disabletls=Yes`.
A server whose certificate cannot be verified needs `skiptlsverify=Yes`.
Shoutrrr logs a warning the first time a send uses either one.

```uri {filename="Ping a check over HTTP on port 8000"}
healthchecks://hc.example.com:8000/ping/CHECK_UUID?disabletls=Yes
```

## Ping Keys and Slugs

A service URL can also name its check by the project's ping key and the check's slug.
The ping key is in the project's settings.
Every check of the project shares it.
The slug is a short name you choose for the check.
It holds lower-case letters, digits, hyphens, and underscores.

With `create=Yes`, Healthchecks creates a check for a slug it does not know yet, on that slug's first ping.

```uri {filename="Create the check on its first ping"}
healthchecks://hc-ping.com/PING_KEY/database-backup?create=Yes
```

Shoutrrr reads a path that ends with a UUID as a check UUID.
It reads any other path as ending with a ping key and a slug.
Whatever comes before them is the base path.

## States

The `state` key sets what a ping tells Healthchecks.

| State        | Meaning                                                       |
|--------------|---------------------------------------------------------------|
| `success`    | The job finished. This is the default.                        |
| `start`      | The job started. Healthchecks then times the run.             |
| `fail`       | The job failed.                                               |
| `log`        | Adds to the check's log without changing its status.          |
| `0` to `255` | The job's exit status. `0` is a success, any other a failure. |

State names match in any case.

```bash {filename="Report a job's exit status from a shell script"}
shoutrrr send --url "healthchecks://hc-ping.com/CHECK_UUID?state=start" --message "backup starting"
output=$(run-backup 2>&1)
shoutrrr send --url "healthchecks://hc-ping.com/CHECK_UUID?state=$?" --message "$output"
```

### Run IDs

When runs of one job can overlap, give the start ping and the ping that ends the run the same `rid`.
Healthchecks then pairs the two and measures the right run time.
A run ID is a UUID you choose, such as one from `uuidgen`.

### Message Level

A sender can set a message level with the `level` param, as `Params.SetLevel` does.
A message at the `Error` level sends a `fail` ping unless the URL or the send params set `state`.
That holds even when they set it to `success`.

## Message

The message is the body of the ping.
Healthchecks keeps it as the ping's log and shows it with the ping's event.
Healthchecks stores only the start of a long message.
Put what matters first.
A send with neither a message nor a title sends a ping without a log.

| Server          | Stored of each ping                                                              |
|-----------------|----------------------------------------------------------------------------------|
| Healthchecks.io | The first 100 kB.                                                                |
| Self-hosted     | The first 10000 bytes, unless the server's `PING_BODY_LIMIT` sets another limit. |

## Errors

A ping that Healthchecks does not record fails the send.

Healthchecks.io answers some of these pings with a success status and says in its reply that it ignored them.
Shoutrrr reads that reply.
The error names the reason.

| Reason         | Cause                                                 |
|----------------|-------------------------------------------------------|
| `not found`    | No check on Healthchecks.io has this UUID.            |
| `rate limited` | The check got more than 5 pings a minute by its UUID. |

Healthchecks replies `OK` to a ping it records and `Created` when that ping also creates its check.
If a success reply is neither of these nor one of the ignored replies above, the send fails with the error `server reply does not confirm the ping`.
This can happen when a proxy in front of your server answers with its own sign-in page.
In that case, let pings pass the proxy without signing in.

A success reply that ends before Shoutrrr can read it fails the send too.
The error is the read error, such as the context's error when the send ran out of time.

Every other refusal has an error status.
The error names the status and the reason Healthchecks gives.

| Status | Reason                | Cause                                                                               |
|--------|-----------------------|-------------------------------------------------------------------------------------|
| 400    | `invalid url format`  | The path is no ping URL on Healthchecks.io, such as one with a base path.           |
| 404    | `not found`           | No check has this ping key and slug, or this UUID on a self-hosted server.          |
| 404    |                       | The path is no ping URL on a self-hosted server, such as one without its base path. |
| 409    | `ambiguous slug`      | Two or more checks of the project share the slug.                                   |
| 429    | `rate limit exceeded` | The check got more than 5 pings a minute by its ping key and slug.                  |

Shoutrrr rejects a service URL or send param that cannot name a ping, before any request.

