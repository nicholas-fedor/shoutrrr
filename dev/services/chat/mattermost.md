# Mattermost

## URL Format

{{< callout type="info" >}}
mattermost://[__`USERNAME`__@]__`HOST`__/__`TOKEN`__[/__`CHANNEL`__][?icon=__`ICON`__][&disabletls=yes][&skiptlsverify=yes]
{{< /callout >}}

### URL Fields

* __UserName__ - Override webhook user
  Default: *empty*
<br>URL part: User
* __Host__ - Mattermost server host (__Required__)
<br>URL part: Host and Port
* __Token__ - Webhook token (__Required__)
<br>URL part: Path
* __Channel__ - Override webhook channel
  Default: *empty*
<br>URL part: Path 2

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __disabletls__ - Send over HTTP instead of HTTPS
  Default: ❌ `No`

* __icon__ - Use emoji or URL as icon (based on presence of http(s):// prefix)
  Default: *empty*
  Aliases: `icon_emoji`, `icon_url`

* __skiptlsverify__ - Skip TLS certificate verification
  Default: ❌ `No`

* __title__ - Notification title, optionally set by the sender
  Default: *empty*


## TLS

Mattermost sends over HTTPS by default.
Set `disabletls=yes` to send over HTTP instead, for a self-hosted server without TLS.
That leaves the connection unencrypted.

Set `skiptlsverify=yes` when the server's certificate cannot be verified, such as a self-signed one.
The connection stays encrypted, but Shoutrrr does not check which server it talks to.

Both options can also be passed as send params, which apply to that send only.
A custom HTTP client set through `SetHTTPClient` keeps its own TLS settings, so `skiptlsverify` does not change it.
Shoutrrr logs a warning the first time a send goes out without TLS, and the first time a send skips certificate verification through its own client.

## Creating a Webhook in MatterMost

1. Open up the Integrations page by clicking on *Integrations* within the menu
![Screenshot 1](1.PNG)

2. Click *Incoming Webhooks*
![Screenshot 2](2.PNG)

3. Click *Add Incoming Webhook*
![Screenshot 3](3.PNG)

4. Fill in the information for the webhook and click *Save*
![Screenshot 4](4.PNG)

5. If you did everything correctly, MatterMost will give you the *URL* to your newly created webhook
![Screenshot 5](5.PNG)

6. Format the service URL

```url
https://mattermost.example.com/hooks/bywsw8zt5jgpte3nm65qjiru6h
                                     └────────────────────────┘
                                       token
mattermost://mattermost.example.com/bywsw8zt5jgpte3nm65qjiru6h
                                    └────────────────────────┘
                                      token
```

## Additional URL configuration

Mattermost provides functionality to post as another user or to another channel, compared to the webhook configuration.
<br/>
To do this, you can add a *user* and/or *channel* to the service URL.

```url
mattermost://shoutrrrUser@mattermost.example.com/bywsw8zt5jgpte3nm65qjiru6h/shoutrrrChannel
             └──────────┘                        └────────────────────────┘ └─────────────┘
                 user                                      token                channel
```

The channel can also be `@username` to send a direct message to that user.

> [!NOTE]
> Mattermost ignores the user override unless a system admin enables [Enable integrations to override usernames](https://docs.mattermost.com/configure/configuration-settings.html#enable-integrations-to-override-usernames), and ignores the icon unless [Enable integrations to override profile picture icons](https://docs.mattermost.com/configure/configuration-settings.html#enable-integrations-to-override-profile-picture-icons) is enabled. See the [Mattermost incoming webhook documentation](https://docs.mattermost.com/developers/integrate/webhooks/incoming).

## Title and Message

A `title` goes on its own line before the message, and either one can be sent alone.
Mattermost requires text in every post, so a send without a title or message fails before any request.

## Using an Icon

You can customize the notification icon using the `icon` query parameter. The icon can be either a Mattermost emoji name or an image URL.

### Emoji Icon

```url
mattermost://mattermost.example.com/TOKEN?icon=rocket
```

### URL Icon

```url
mattermost://mattermost.example.com/TOKEN?icon=https://example.com/logo.png
```

## Passing parameters via code

You can also pass parameters to the `Send` function. The following example contains all parameters that are currently supported.

```go
params := &types.Params{
    "username":      "overwriteUserName",
    "channel":       "overwriteChannel",
    "icon":          "overwriteIcon",
    "title":         "overwriteTitle",
    "disabletls":    "yes",
    "skiptlsverify": "yes",
}

err := service.Send("this is a message", params)
```

These override the options passed via the URL for that send only.
The `icon_emoji` and `icon_url` params are aliases for `icon`.
Each one sets an image URL when the value starts with `http://` or `https://`, and an emoji name otherwise.

