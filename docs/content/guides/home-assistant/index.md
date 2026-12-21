---
title: "Home Assistant"
weight: 4
# Older links to /examples/ lead to this page.
aliases:
  - /examples/
  - /examples/home-assistant/
---

## Overview

Home Assistant can receive Shoutrrr notifications in two ways.

Use the dedicated `homeassistant` service to create persistent notifications or call notify actions through the REST API with a long-lived access token.

Use a webhook URL only when an automation should run from an unauthenticated `POST` to `/api/webhook/<webhook_id>`.

## REST notifications

Create a long-lived access token in your Home Assistant profile, then send to the REST API.
Replace the following:

- `LONG_LIVED_TOKEN`: the long-lived access token
- `HOST`: the host name or IP address of your Home Assistant instance

{{< tabs >}}

{{< tab name="HTTPS (Default)" >}}

```url {filename="Home Assistant REST URL for HTTPS"}
homeassistant://LONG_LIVED_TOKEN@HOST
```

{{< /tab >}}

{{< tab name="HTTP" >}}

```url {filename="Home Assistant REST URL for HTTP"}
homeassistant://LONG_LIVED_TOKEN@HOST:8123/?disabletls=yes
```

{{< /tab >}}

{{< /tabs >}}

```bash {filename="Send a persistent notification"}
shoutrrr send --url "homeassistant://LONG_LIVED_TOKEN@homeassistant.local:8123/?disabletls=yes&title=Update" --message "Hello, Home Assistant!"
```

Reuse `nid` when later messages should replace the same persistent notification instead of stacking.

```url
homeassistant://LONG_LIVED_TOKEN@homeassistant.local:8123/?disabletls=yes&nid=watchtower
```

Call a notify action such as a companion-app notifier with `service`:

```url
homeassistant://LONG_LIVED_TOKEN@ha.example.com?service=notify.mobile_app_phone
```

## Webhook trigger

Configure a webhook trigger in Home Assistant, then POST JSON to `/api/webhook/WEBHOOK_ID`.
Replace the following:

- `HOST`: the host name or IP address of your Home Assistant instance
- `PORT`: the port Home Assistant listens on, usually `8123`
- `WEBHOOK_ID`: the ID of the webhook trigger

In the automation, read the message from `{{ trigger.json.message }}`.

{{< tabs >}}

{{< tab name="HTTPS (Default)" >}}

```url {filename="Generic Service URL for HTTPS"}
generic://HOST:PORT/api/webhook/WEBHOOK_ID?template=json
```

{{< /tab >}}

{{< tab name="HTTP" >}}

```url {filename="Generic Service URL for HTTP"}
generic://HOST:PORT/api/webhook/WEBHOOK_ID?template=json&disabletls=yes
```

{{< /tab >}}

{{< /tabs >}}

```bash {filename="Send Command to a webhook"}
shoutrrr send --url "generic://192.0.2.10:8123/api/webhook/WEBHOOK_ID?template=json&disabletls=yes" --message "Hello, Home Assistant!"
```

> [!NOTE]
> Webhook IDs are unauthenticated. Treat them like passwords and keep `local_only` enabled unless internet access is required.
