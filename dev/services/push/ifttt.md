# IFTTT

## URL Format

{{< callout type="info" >}}
ifttt://__`KEY`__/?events=__`EVENT_1`__[,__`EVENT_2`__,...][&value1=__`VALUE_1`__][&value2=__`VALUE_2`__][&value3=__`VALUE_3`__]
{{< /callout >}}

### URL Fields

* __WebHookID__ (__Required__)
<br>URL part: Host

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __events__ - The webhook events to trigger (__Required__)

* __title__ - Notification title, optionally set by the sender
  Default: *empty*

* __messagevalue__ - Sets the corresponding value field to the notification message
  Default: `2`

* __titlevalue__ - Sets the corresponding value field to the notification title
  Default: `0`

* __value1__ - The value1 field of the webhook payload
  Default: *empty*

* __value2__ - The value2 field of the webhook payload
  Default: *empty*

* __value3__ - The value3 field of the webhook payload
  Default: *empty*


## Sending to several events

Each event in the `events` param gets its own request, in order.
An event that fails does not stop the events after it, and the error names every event that failed.
An empty event name, as in `events=a,`, is rejected before any request.

