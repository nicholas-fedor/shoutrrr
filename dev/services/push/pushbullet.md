# Pushbullet

## URL Format

{{< url-format >}}
pushbullet://__`API_TOKEN`__[/__`DEVICE`__/#__`CHANNEL`__/__`EMAIL`__]
{{< /url-format >}}

### URL Fields

* __Token__ (__Required__)
<br>URL part: Host
* __Targets__ - Devices, e-mail addresses, or #channels to push to. All devices when left out
  Default: *empty*
<br>URL part: Path

### Query/Param Props

Props can be given in the params argument or in the URL query, as `?key=value&key=value`.

* __title__ - Notification title, optionally set by the sender
  Default: `Shoutrrr notification`


## Sending to several targets

Each device, channel, and e-mail address in the URL gets its own push, in order.
A target that fails does not stop the targets after it and the error names every target that failed.

## Delivery

A push counts as sent once Pushbullet accepts it, since Pushbullet answers every failure with an error status.
Shoutrrr does not compare Pushbullet's copy of the push with the message.

