# WeCom

Send notifications to WeChat Work (Enterprise WeChat) using webhook bots.

## URL Format

{{< url-format >}}
wecom://__`KEY`__
{{< /url-format >}}

### URL Fields

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __key__ - Bot webhook key (__Required__)

* __mentioned_list__ - Users to mention (comma-separated)
  Default: *empty*

* __mentioned_mobile_list__ - Mobile numbers to mention (comma-separated)
  Default: *empty*


- `KEY`: The webhook key from your WeChat Work bot (required). It consists of letters, digits, hyphens, and underscores, and a `key` query parameter or send param replaces it.

### Example URL

```url
wecom://693a91f6-7a0c-4bc4-97a0-0ec2f6a5aaa1
```

## Create a Webhook Bot in WeChat Work

Official Documentation: [Webhook Bot Guide](https://developer.work.weixin.qq.com/document/path/99110)

1. __Create a Group Bot__:
   a. Open WeChat Work on PC or Web.
   b. Find the target group for receiving notifications.
   c. Right-click the group and select "Add Group Bot".
   d. In the dialog, click "Create a Bot".
   e. Enter a custom bot name and click "Add".
   f. You will receive a webhook URL.

2. __Get the Webhook Key__:
   - The webhook URL will look like: `https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=KEY`
   - `KEY` is the value after `?key=` in the URL.

3. __Configure Shoutrrr__:
   - Use the key in the Shoutrrr URL: `wecom://KEY`

### Message Features

- Supports text messages up to 2048 bytes of UTF-8, the limit WeCom sets for text content
- Can mention users by user ID with the `mentioned_list` parameter, or everyone with `@all`
- Can mention users by mobile number with the `mentioned_mobile_list` parameter
- Both lists are comma-separated, so one parameter can mention several users

### Example with Mentions

```bash
shoutrrr send "wecom://KEY?mentioned_list=@all" "Alert message"
shoutrrr send "wecom://KEY?mentioned_list=USER_ID_1,USER_ID_2&mentioned_mobile_list=MOBILE_NUMBER" "Alert message"

