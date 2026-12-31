---
title: "Faraz SMS"
---

Upstream docs: <https://docs.farazsms.com>

[Faraz SMS](https://farazsms.com) is an SMS service. Shoutrrr sends each notification as an SMS through the official Faraz SMS web service at <https://api.farazsms.com>.

## URL Format

{{< url-format >}}
farazsms://__`API_KEY`__@__`LINE_NUMBER`__/__`RECIPIENT_1`__[/__`RECIPIENT_2`__/...][?title=__`TITLE`__][&numberformat=__`english|persian`__][&pattern=__`CODE`__][&attribute=__`NAME`__]
{{< /url-format >}}

{{% service-config %}}

## Getting Started

1. Create an API key in the Faraz SMS panel.
2. Note the sender line number and the recipient mobile numbers.
3. Build a service URL with the API key as the user, the line number as the host, and each recipient as a path segment.

```uri {filename="Send an SMS with Faraz SMS"}
farazsms://API_KEY@3000505/09120000000
```

Anyone who has the URL can send SMS with that API key.
Treat the service URL as a secret.

Requests are JSON POST requests authenticated with the `Api-Key` header.

## Messages

A `title` goes on the first line, before the message.
A send with neither a title nor a line of text fails before any request.

By default, Shoutrrr posts every recipient in one request to `/ws/v1/sms/simple`.

`numberformat` is `english` by default. It can also be `persian`.

### Pattern Messages

When `pattern` is set to a pattern code, Shoutrrr posts each recipient separately to `/ws/v1/sms/pattern`.
The message is sent as the pattern attribute named by `attribute`, which defaults to `message`.

```uri {filename="Send a pattern SMS"}
farazsms://API_KEY@3000505/09120000000?pattern=PATTERN_CODE&attribute=code
```
