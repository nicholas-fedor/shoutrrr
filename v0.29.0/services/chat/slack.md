# Slack

> [!WARNING] New URL format
> The URL format for Slack has been changed to allow for API- as well as webhook tokens.
> Using the old format (`slack://WORKSPACE_ID/WEBHOOK_ID/WEBHOOK_TOKEN`) will still work as before and will automatically be upgraded to
> the new format when used.

The Slack notification service uses either [Slack Webhooks](https://api.slack.com/messaging/webhooks) or the
[Bot API](https://api.slack.com/methods/chat.postMessage) to send messages.

See the [guides](../../../guides/slack/) for information on how to get your *token*.

## URL Format

> [!NOTE]
> Note that the token uses a prefix to determine the type, usually either `hook` (for webhooks) or `xoxb` (for bot API).

### URL Fields

* __Token__ - API Bot token (__Required__)
<br>URL part: User and Password
* __Channel__ - Channel to send messages to in Cxxxxxxxxxx format (__Required__)
<br>URL part: Host

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __botname__ - Bot name
  Default: *empty*
  Aliases: `username`

* __color__ - Message left-hand border color
  Default: *empty*

* __icon__ - Use emoji or URL as icon (based on presence of http(s):// prefix)
  Default: *empty*
  Aliases: `icon_emoji`, `icon_url`

* __thread_ts__ - ts value of the parent message (to send message as reply in thread)
  Default: *empty*

* __title__ - Prepended text above the message
  Default: *empty*


> [!NOTE] Color format
> The format for the `Color` prop follows the [Slack docs](https://api.slack.com/reference/messaging/attachments#fields)
> but `#` needs to be escaped as `%23` when passed in a URL.
> So <span style="background:#ff8000;width:.9em;height:.9em;display:inline-block;vertical-align:middle"></span><code>#ff8000</code> would be `%23ff8000` etc.

## Message Lines

Each line of the message goes out as its own attachment, in the configured color.
Blank lines are left out, and so is the carriage return of a CRLF line break.
Slack allows up to 100 attachments in a message, so the 100th attachment holds the rest of the message as written, without trailing whitespace.
A send with no title and no line of text fails before it reaches Slack.

## Getting the Channel ID

> [!NOTE]
> Only needed for Bot API tokens. Use `webhook` as the channel for Webhook tokens.
<!-- markdownlint-disable -->
1. In the channel you wish to post to, open **Channel Details** by clicking on the channel title.
   <figure><img alt="Opening channel details screenshot" src="../../../guides/slack/app-api-select-channel.png" height="270" /></figure>

2. Copy the Channel ID from the bottom of the popup and append it to your Shoutrrr URL.
   <figure><img alt="Copy channel ID screenshot" src="../../../guides/slack/app-api-channel-details-id.png" height="99" /></figure>
<!-- markdownlint-restore -->

## Examples

```uri {filename="Bot API"}
slack://xoxb:123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N@C001CH4NN3L?color=good&title=Great+News&icon=man-scientist&botname=Shoutrrrbot
```

```uri {filename="Webhook"}
slack://hook:WNA3PBYV6-F20DUQND3RQ-Webc4MAvoacrpPakR8phF0zi@webhook?color=good&title=Great+News&icon=man-scientist&botname=Shoutrrrbot
```

