---
title: "Google Chat"
---

## URL Format

Your Google Chat Incoming Webhook URL will look like this:

{{< callout type="info" >}}
https://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__
{{< /callout >}}

The shoutrrr service URL should look like this:

{{< callout type="info" >}}
googlechat://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__
{{< /callout >}}

In other words the incoming webhook URL with `https` replaced by `googlechat`.

The space path, `key`, and `token` are all required.
Google Chat includes them in every webhook URL.
The host can be left out, as in `googlechat:///v1/spaces/SPACE_ID/messages?key=KEY&token=TOKEN`, in which case `chat.googleapis.com` is used.

Google Chat was previously known as Hangouts Chat. Using `hangouts` in
the service URL instead `googlechat` is still supported, although
deprecated.

## Creating an incoming webhook in Google Chat

1. Open the room you would like to add Shoutrrr to and open the chat
room menu.
![Screenshot 1](hangouts-1.png)

2. Then click on *Configure webhooks*.
![Screenshot 2](hangouts-2.png)

3. Name the webhook and save.
![Screenshot 3](hangouts-3.png)

4. Copy the URL.
![Screenshot 4](hangouts-4.png)

5. Format the service URL by replacing `https` with `googlechat`.
