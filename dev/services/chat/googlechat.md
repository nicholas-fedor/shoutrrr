# Google Chat

## URL Format

Your Google Chat Incoming Webhook URL will look like this:

{{< url-format >}}
https://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__
{{< /url-format >}}

The shoutrrr service URL should look like this:

{{< url-format >}}
googlechat://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__[&threadkey=__`THREAD_KEY`__][&messagereplyoption=__`REPLY_OPTION`__]
{{< /url-format >}}

In other words the incoming webhook URL with `https` replaced by `googlechat`.

### URL Fields

* __Host__ - Webhook host
  Default: `chat.googleapis.com`
<br>URL part: Host
* __Path__ - Webhook path, such as /v1/spaces/SPACE_ID/messages (__Required__)
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __key__ - Webhook key (__Required__)

* __token__ - Webhook token (__Required__)

* __messagereplyoption__ - What to do when the message cannot join the thread
  Default: `REPLY_MESSAGE_FALLBACK_TO_NEW_THREAD`
  Possible values: `REPLY_MESSAGE_FALLBACK_TO_NEW_THREAD`, `REPLY_MESSAGE_OR_FAIL`

* __threadkey__ - Name of the thread to post to, any text
  Default: *empty*


The space path, `key`, and `token` are all required.
Google Chat includes them in every webhook URL.

The host is always `chat.googleapis.com`.
It can be left out, as in `googlechat:///v1/spaces/SPACE_ID/messages?key=KEY&token=TOKEN`.
Shoutrrr rejects any other host, because it would receive the webhook's key and token.

Google Chat was previously known as Hangouts Chat.
Using `hangouts` in the service URL instead of `googlechat` is still supported, although deprecated.

## Threads

Each message starts a new thread by default.
To collect messages in one thread, set `threadkey` to a name of your choice:

```url
googlechat://chat.googleapis.com/v1/spaces/SPACE_ID/messages?key=KEY&token=TOKEN&threadkey=THREAD_KEY
```

The first message with a thread key starts the thread, and later messages with the same key reply to it.
A `threadkey` send param chooses the thread of a single message.

`messagereplyoption` sets what happens when a message cannot join the thread:

- `REPLY_MESSAGE_FALLBACK_TO_NEW_THREAD` starts a new thread. This is the default.
- `REPLY_MESSAGE_OR_FAIL` fails the send.

Google Chat supports replies only in named spaces.
For more details, see Google's [webhook documentation](https://developers.google.com/workspace/chat/quickstart/webhooks).

## Creating an incoming webhook in Google Chat

Webhooks need a Business or Enterprise Google Workspace account whose organization allows them.
They cannot be set up in the mobile app.

1. Open [Google Chat](https://chat.google.com) in a browser and go to the space that should receive the messages.
2. Click the arrow next to the space title, then click __Apps & integrations__.
3. Click __Add webhooks__.
4. Enter a name and, optionally, an avatar URL, then click __Save__.
5. Click __More__ next to the webhook, then click __Copy link__.
6. Replace `https` with `googlechat` in the copied URL to get the service URL.

