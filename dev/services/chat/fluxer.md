# Fluxer

Upstream docs: <https://docs.fluxer.com/http-api/webhooks/>

[Fluxer](https://fluxer.com) is an open-source chat app for friends, groups, and communities.
Shoutrrr posts each message to a Fluxer channel through a webhook.

The service works with the instance at [fluxer.com](https://fluxer.com) and with a [self-hosted](https://docs.fluxer.com/operator/docker/) instance.

## URL Format

{{< callout type="info" >}}
fluxer://__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]/webhooks/__`WEBHOOK_ID`__/__`TOKEN`__[?title=__`TITLE`__][&username=__`USERNAME`__][&avatar=__`AVATAR_URL`__][&thread_id=__`THREAD_ID`__]
{{< /callout >}}

### URL Fields

* __Host__ - Host of the webhook URL, such as fluxer.com, with an optional port (__Required__)
<br>URL part: Host and Port
* __BasePath__ - Path before /webhooks in the webhook URL, such as /api
  Default: *empty*
<br>URL part: Path
* __WebhookID__ - Webhook ID (__Required__)
<br>URL part: Path 3
* __Token__ - Webhook token (__Required__)
<br>URL part: Path 4

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __avatar__ - URL of an avatar shown for each message in place of the webhook's own
  Default: *empty*

* __disabletls__ - Send over HTTP instead of HTTPS
  Default: ❌ `No`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __thread_id__ - ID of a thread in the webhook's channel to post in
  Default: *empty*

* __title__ - Title, sent as the first line of the message
  Default: *empty*

* __username__ - Name shown for each message in place of the webhook's own
  Default: *empty*


## Getting Started

1. Create a webhook for a channel in Fluxer.
2. Copy the webhook's URL, such as `https://fluxer.com/api/webhooks/WEBHOOK_ID/TOKEN`.
3. Replace `https` with `fluxer`.

```uri {filename="Post to a channel on fluxer.com"}
fluxer://fluxer.com/api/webhooks/WEBHOOK_ID/TOKEN
```

Anyone who has the URL can post to the channel.
Treat the service URL as a secret.

### Self-hosted Instances

A self-hosted instance shows its webhook URLs with its own host.
Keep the whole path of the URL, since the path before `/webhooks` differs between instances.

```uri {filename="Post to a channel on a self-hosted instance"}
fluxer://chat.example.com/api/webhooks/WEBHOOK_ID/TOKEN
```

An instance that is reached over HTTP needs `disabletls=Yes`.
An instance whose certificate cannot be verified needs `skiptlsverify=Yes`.
Shoutrrr logs a warning the first time a send uses either one.

```uri {filename="Post over HTTP on port 8080"}
fluxer://chat.example.com:8080/api/webhooks/WEBHOOK_ID/TOKEN?disabletls=Yes
```

### API Version

Fluxer documents every path of its API under the version `v1`.
The webhook URL that Fluxer shows names no version.
Shoutrrr posts to the `v1` path of the webhook, such as `/api/v1/webhooks/WEBHOOK_ID/TOKEN`.
A webhook URL that already names a version keeps it.

## Messages

The message is posted as the content of a Fluxer message, which Fluxer shows as Markdown.
A `title` goes on the first line, before the message.

```uri {filename="Post with a title"}
fluxer://fluxer.com/api/webhooks/WEBHOOK_ID/TOKEN?title=Nightly+backup
```

A send with neither a title nor a line of text fails before any request, since Fluxer refuses an empty message.

The message level is not used.

### Long Messages

Fluxer takes 4000 characters of content from a webhook.
It counts them in UTF-16 code units.
An emoji outside the Basic Multilingual Plane counts as two.

Shoutrrr posts a longer text as several messages.
It splits at a space or a line break when one lies within the last 100 characters of a part.
A part that fails does not stop the parts after it.
Shoutrrr attempts them until the send's deadline passes or the send is canceled.
When a part fails, the error names it, as in `part 2 of 3`.

## Name and Avatar

Each message is shown under the webhook's own name and avatar.
The `username` and `avatar` keys replace them for the messages Shoutrrr posts.

| Key        | Value                                                                   |
|------------|-------------------------------------------------------------------------|
| `username` | A name of 1 to 80 characters.                                           |
| `avatar`   | An `http` or `https` URL of an image. Fluxer skips one it cannot fetch. |

```uri {filename="Post as Backup Bot"}
fluxer://fluxer.com/api/webhooks/WEBHOOK_ID/TOKEN?username=Backup+Bot
```

## Threads

The `thread_id` key names a thread in the webhook's channel.
Messages are then posted in that thread.

A webhook of a forum or media channel needs `thread_id`, since such a channel takes messages only in its posts.
Shoutrrr does not start a new post.

## Mentions

A mention in the text, such as `@everyone`, notifies no one.
Fluxer notifies only the mentions that a webhook message allows, and Shoutrrr allows none.

## Errors

A message that Fluxer refuses fails the send.
The error names the status and Fluxer's error code.
For a request that fails validation, it also names up to five fields with the code of each.

| Error                                                                        | Cause                                                         |
|------------------------------------------------------------------------------|---------------------------------------------------------------|
| `404 Not Found: UNKNOWN_WEBHOOK`                                             | The webhook ID or the token is wrong, or the webhook is gone. |
| `404 Not Found: UNKNOWN_CHANNEL`                                             | `thread_id` names no thread in the webhook's channel.         |
| `404 Not Found: NOT_FOUND`                                                   | The path before `/webhooks` is not the instance's API.        |
| `400 Bad Request: INVALID_FORM_BODY (username: WEBHOOK_NAME_LENGTH_INVALID)` | The `username` is longer than 80 characters.                  |
| `400 Bad Request: WEBHOOK_FORUM_TARGET_REQUIRED`                             | The webhook's channel is a forum and `thread_id` is not set.  |
| `429 Too Many Requests: RATE_LIMITED`                                        | The webhook got more than 60 messages in a minute.            |

Shoutrrr does not send a refused message again.

Fluxer's own description of an error is left out of the error text.
Fluxer writes it in the language of the request.
It can also repeat parts of the message.

