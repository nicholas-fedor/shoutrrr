# Zulip Chat

[Zulip](https://zulip.com/) is an open-source group chat application that supports both live and asynchronous conversations.
Shoutrrr's Zulip service sends notifications to Zulip streams using bot credentials.

## URL Format

{{< callout type="info" >}}
zulip://__`BOT_MAIL`__:__`BOT_KEY`__@__`HOST`__/[?stream=__`STREAM`__][&topic=__`TOPIC`__]
{{< /callout >}}

### URL Fields

* __BotMail__ - Bot e-mail address (__Required__)
<br>URL part: User
* __BotKey__ - API key (__Required__)
<br>URL part: Password
* __Host__ - API server hostname (with optional port) (__Required__)
<br>URL part: Host

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __read_by_sender__ - Mark the message read by its sender
  Default: ❌ `No`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __stream__ - Target stream name
  Default: *empty*

* __title__ - Notification title prepended to message
  Default: *empty*

* __to__ - Comma-separated user IDs or emails for DMs
  Default: *empty*

* __topic__ - Stream topic
  Default: *empty*

* __type__ - Message type (channel or direct)
  Default: *empty*


> [!NOTE]
> When constructing the service URL manually, the `@` in the bot e-mail address must be
> URL-encoded as `%40`. When using the Go API or the playground, this is handled automatically.

> [!NOTE]
> The __`HOST`__ field may include a non-standard port (e.g., `zulip.example.com:8443`).
> When using the default HTTPS port (443), the port can be omitted.
> For a self-hosted server, the host can also be a single-label name such as `localhost`, an IPv4 address, or an IPv6 address in brackets (e.g., `[2001:db8::1]:8443`).

## Bot Setup

To use Shoutrrr with Zulip, you need to create a bot in your Zulip organization:

1. Go to __Settings__ → __Personal settings__ → __Bots__
2. Click __Add a new bot__
3. Choose __Generic bot__ as the bot type
4. Fill in the bot name and optionally an avatar
5. Click __Create bot__
6. Copy the bot's __email__ and __API key__

Use the bot email as `BOT_MAIL` and the API key as `BOT_KEY` in your service URL.
Zulip authenticates every request with both, so a URL that leaves out either one is rejected.
So is a URL with an empty API key.

## Stream and Topic

The `stream`, `topic`, and `title` values can be provided in the service URL or overridden at send time using `types.Params`:

- __Stream__: The name of the Zulip stream to send messages to (e.g., `general`, `alerts`). A channel message needs a stream, so a send without one fails before any request.
- __Topic__: The message topic within the stream (e.g., `server-monitoring`). Zulip topics keep conversations organized within a stream.
- __Title__: A notification title that is prepended to the message content. If no `topic` is set, the `title` is used as the topic instead.

Without a topic or a title, the message is sent with an empty topic.
Zulip 10.0 and later post it to the stream's general chat, unless the organization requires topics.
Older servers reject a message without a topic.

## Examples

```uri {filename="Basic notification"}
zulip://alerts-bot%40zulip.example.com:BOT_KEY@zulip.example.com?stream=alerts
```

```uri {filename="With stream and topic in URL"}
zulip://alerts-bot%40zulip.example.com:BOT_KEY@zulip.example.com?stream=alerts&topic=monitoring
```

```uri {filename="With custom port"}
zulip://alerts-bot%40zulip.example.com:BOT_KEY@zulip.example.com:8443?stream=general
```

```go {filename="Override stream and topic at send time"}
sender, _ := shoutrrr.CreateSender(url)

params := make(types.Params)
params["stream"] = "alerts"
params["topic"] = "disk-space-warning"

sender.Send("Disk usage exceeded 90% on server-01", &params)
```

```go {filename="Add a notification title to the message"}
params := make(types.Params)
params["title"] = "Deployment Notification"

sender.Send("Deployed v2.3.1 to production", &params)
```

```go {filename="Override topic at send time"}
params := make(types.Params)
params["topic"] = "deployment-notification"

sender.Send("Deployed v2.3.1 to production", &params)
```

```bash {filename="Using the CLI"}
shoutrrr send --url "zulip://alerts-bot%40zulip.example.com:BOT_KEY@zulip.example.com?stream=alerts" --message "Server restarted"
```

## Direct Messages

To send a direct message, set the `type` parameter to `direct` and provide recipients via the `to` parameter (comma-separated emails or user IDs). The `stream` value can serve as a fallback recipient list for direct messages. The `topic` parameter is ignored for direct messages (only channels use topics).

List either user IDs or e-mail addresses, not both, because Zulip rejects a recipient list that mixes them.
User IDs are sent to Zulip as numbers.

```go {filename="Direct message via params"}
params := make(types.Params)
params["type"] = "direct"
params["to"] = "dana@example.com,kai@example.com"

sender.Send("Hello via DM", &params)
```

``` {filename="Direct message service URL"}
zulip://alerts-bot%40zulip.example.com:BOT_KEY@zulip.example.com?type=direct&to=dana@example.com,kai@example.com
```

## Zulip Versions

| Feature | Zulip version |
| --- | --- |
| Channel messages | Any |
| Direct messages | 7.0 or later |
| `read_by_sender` | 8.0 or later |
| An empty topic, posted to the stream's general chat | 10.0 or later |
| Server-side limits | 4.0 or later, and older servers use the defaults |

A channel message is the default, also selected with `type=channel`.
Shoutrrr sends it to Zulip with the message type `stream`, which every Zulip version accepts.

## TLS

Zulip sends over HTTPS.
Set `skiptlsverify=yes` when the server's certificate cannot be verified, such as the self-signed one that Zulip's installer creates with `--self-signed-cert`.
The connection stays encrypted, but Shoutrrr does not check which server it talks to.
The setting also applies to the server-side limits request.

The option can also be passed as a send param, which applies to that send only.
A custom HTTP client set through `SetHTTPClient` or the `HTTPClient` field keeps its own TLS settings, so `skiptlsverify` does not change it.
Shoutrrr logs a warning the first time a send skips certificate verification through its own client.

## Server-Side Limits

The service fetches `max_message_length` and `max_topic_length` from Zulip's register endpoint on the first send (with 10s timeout). If the request fails or returns zero values, it falls back to 10,000 characters for content and 60 characters for topics. Like Zulip, the length checks count Unicode characters, not bytes.

When the request fails, the next send asks again. Once the server answers, the service keeps its limits.

The register endpoint always creates an event queue on the server.
Shoutrrr subscribes it to no events and deletes it at the end of that send.

