# Lark

Send notifications to Lark using a custom bot webhook.

## URL Format

{{< callout type="info" >}}
lark://__`HOST`__/__`TOKEN`__[?secret=__`SECRET`__][&title=__`TITLE`__][&link=__`LINK`__]
{{< /callout >}}

### URL Fields

* __Host__ - Custom bot URL Host
  Default: `open.larksuite.com`
<br>URL part: Host
* __Path__ - Custom bot token (__Required__)
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __link__ - Optional link URL
  Default: *empty*

* __secret__ - Custom bot secret
  Default: *empty*

* __title__ - Message Title
  Default: *empty*


- `HOST`: The bot API host (`open.larksuite.com` for Lark, `open.feishu.cn` for Feishu).
- `TOKEN`: The bot webhook token (required), the last segment of the webhook URL. It must be one path segment, so a token with a slash, or a token of `.` or `..`, is rejected.
- `SECRET`: Optional bot secret for signed requests.
- `TITLE`: Optional message title (switches to post format if set).
- `LINK`: Optional URL to include as a clickable link in the message.

### Example URL

```url
lark://open.larksuite.com/TOKEN?secret=SECRET&title=Alert&link=https://example.com
```

## Message Size

Lark limits the request body of a custom bot message to 20 KB, which Shoutrrr counts as 20,480 bytes.
The limit covers the whole JSON body, so all of these parts count toward it:

- The message, as UTF-8 with JSON escapes such as `\"` and `\n`.
- The `title`, which turns the message into a post.
- The `link`, which only a post with a title includes.
- The `timestamp` and `sign` fields that a `secret` adds.

A body over the limit fails the send before any request is made.

## Create a Custom Bot in Lark

Official Documentation: [Custom Bot Guide](https://open.larksuite.com/document/client-docs/bot-v3/add-custom-bot)

1. __Invite the Custom Bot to a Group__:
   a. Open the target group, click `More` in the upper-right corner, and then select `Settings`.
   b. In the `Settings` panel, click `Group Bot`.
   c. Click `Add a Bot` under `Group Bot`.
   d. In the `Add Bot` dialog, locate `Custom Bot` and select it.
   e. Set the bot’s name and description, then click `Add`.
   f. Copy the webhook address and click `Finish`.

2. __Get Host and Token__:
   - For __Lark__: Use `open.larksuite.com` as `HOST`.
   - For __Feishu__: Use `open.feishu.cn` as `HOST`.
   - `TOKEN` is the last segment of the webhook URL, as in `https://open.larksuite.com/open-apis/bot/v2/hook/TOKEN`.

3. __Get Secret (Optional)__:
   a. In group settings, open the bot list, find your custom bot, and select it to access its configuration.
   b. Under `Security Settings`, enable `Signature Verification`.
   c. Click `Copy` to save the secret.
   d. Click `Save` to apply the changes.

