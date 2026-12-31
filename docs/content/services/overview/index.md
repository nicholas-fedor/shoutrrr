---
title: "Services Overview"
linkTitle: "Overview"
weight: 1
---

## Chat Services

Click on the service for a more thorough explanation.

| Service                            | URL format                                                                                                                                                                                          |
|------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| [Discord](../chat/discord/)        | *discord://__`TOKEN`__@__`WEBHOOK_ID`__[?thread_id=__`THREAD_ID`__]*                                                                                                                                |
| [Fluxer](../chat/fluxer/)          | *fluxer://__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]/webhooks/__`WEBHOOK_ID`__/__`TOKEN`__[?thread_id=__`THREAD_ID`__]*                                                                              |
| [Google Chat](../chat/googlechat/) | *googlechat://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__*                                                                                                |
| [Hangouts](../chat/hangouts/)*     | *hangouts://chat.googleapis.com/v1/spaces/__`SPACE_ID`__/messages?key=__`KEY`__&token=__`TOKEN`__*                                                                                                  |
| [Lark](../chat/lark/)              | *lark://__`HOST`__/__`TOKEN`__[?secret=__`SECRET`__][&title=__`TITLE`__][&link=__`LINK`__]*                                                                                                         |
| [Matrix](../chat/matrix/)          | *matrix://[__`USER`__]:__`PASSWORD`__@__`HOST`__[:__`PORT`__]/[?rooms=__`ROOM_1`__[,__`ROOM_2`__]]*                                                                                                 |
| [Mattermost](../chat/mattermost/)  | *mattermost://[__`USERNAME`__@]__`HOST`__/__`TOKEN`__[/__`CHANNEL`__]*                                                                                                                              |
| [Rocketchat](../chat/rocketchat/)  | *rocketchat://[__`USERNAME`__@]__`HOST`__/__`INTEGRATION_ID`__/__`TOKEN`__[/__`CHANNEL`__&#124;@__`USER`__]*                                                                                        |
| [Signal](../chat/signal/)†         | *signal://[__`USER`__[:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/__`SOURCE_PHONE`__/__`RECIPIENT_1`__[/__`RECIPIENT_2`__/...]*                                                                       |
| [Slack](../chat/slack/)            | *slack://{hook&#124;xoxb}:__`TOKEN`__@__`CHANNEL`__[?botname=__`BOT_NAME`__]*                                                                                                                       |
| [Teams](../chat/teams/)            | *teams://?host=__`WORKFLOW_URL`__*                                                                                                                                                                  |
| [Telegram](../chat/telegram/)      | *telegram://__`TOKEN`__@telegram?chats=__`CHAT_1`__[,__`CHAT_2`__,...]*                                                                                                                             |
| [WeCom](../chat/wecom/)            | *wecom://__`KEY`__*                                                                                                                                                                                 |
| [XMPP](../chat/xmpp/)              | *xmpp://__`USER`__:__`PASSWORD`__@__`HOST`__[:__`PORT`__]/?to=__`JID`__[&rooms=__`ROOM_JID`__]* or *xmpps://__`USER`__:__`PASSWORD`__@__`HOST`__[:__`PORT`__]/?to=__`JID`__[&rooms=__`ROOM_JID`__]* |
| [Zulip Chat](../chat/zulip/)       | *zulip://__`BOT_MAIL`__:__`BOT_KEY`__@__`HOST`__/[?stream=__`STREAM`__][&topic=__`TOPIC`__]*                                                                                                        |

\* Deprecated

† A group ID can contain `/` and span several path segments, ending at the next phone number, username, or group ID. For example, `signal://localhost:8080/+18005550100/group.ABCD/EFGH=/+18005550101` sends to the group `group.ABCD/EFGH=` and the phone number `+18005550101`.

## Push Services

| Service                                  | URL format                                                                                                                         |
|------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------|
| [Bark](../push/bark/)                    | *bark://:__`DEVICE_KEY`__@__`HOST`__[:__`PORT`__][/__`PATH`__]*                                                                    |
| [Gotify](../push/gotify/)                | *gotify://__`HOST`__[:__`PORT`__][/__`PATH`__]/__`TOKEN`__*                                                                        |
| [Home Assistant](../push/homeassistant/) | *homeassistant://__`LONG_LIVED_TOKEN`__@__`HOST`__[:__`PORT`__][/__`BASE_PATH`__]*                                                 |
| [IFTTT](../push/ifttt/)                  | *ifttt://__`KEY`__/?events=__`EVENT_1`__[,__`EVENT_2`__,...][&value1=__`VALUE_1`__][&value2=__`VALUE_2`__][&value3=__`VALUE_3`__]* |
| [Join](../push/join/)                    | *join://shoutrrr:__`API_KEY`__@join/?devices=__`DEVICE_ID_1`__[,__`DEVICE_ID_2`__,...][&icon=__`ICON`__][&title=__`TITLE`__]*      |
| [MQTT](../push/mqtt/)                    | *mqtt://[[__`USERNAME`__][:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/__`TOPIC`__*                                                   |
| [Ntfy](../push/ntfy/)                    | *ntfy://[__`USERNAME`__:__`PASSWORD`__@]__`HOST`__/__`TOPIC`__*                                                                    |
| [Pushbullet](../push/pushbullet/)        | *pushbullet://__`API_TOKEN`__[/__`DEVICE`__/#__`CHANNEL`__/__`EMAIL`__]*                                                           |
| [Pushover](../push/pushover/)            | *pushover://shoutrrr:__`API_TOKEN`__@__`USER_KEY`__/[?devices=__`DEVICE_1`__[,__`DEVICE_2`__,...]]*                                |
| [Signalgrid](../push/signalgrid/)        | *signalgrid://__`CLIENT_KEY`__@__`CHANNEL`__*                                                                                      |

## Incident Services

| Service                                   | URL format                                                                                                                                |
|-------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------|
| [Healthchecks](../incident/healthchecks/) | *healthchecks://__`HOST`__[/__`BASE_PATH`__]/__`CHECK_UUID`__* or *healthchecks://__`HOST`__[/__`BASE_PATH`__]/__`PING_KEY`__/__`SLUG`__* |
| [OpsGenie](../incident/opsgenie/)         | *opsgenie://[__`HOST`__]/__`API_KEY`__[?responders=__`RESPONDER_1`__[,__`RESPONDER_2`__]]*                                                |
| [PagerDuty](../incident/pagerduty/)       | *pagerduty://[__`HOST`__[:__`PORT`__]]/__`INTEGRATION_KEY`__[?__`QUERY_PARAMETERS`__]*                                                    |
| [Watchgoose](../incident/watchgoose/)     | *watchgoose://__`CHECK_UUID`__* or *watchgoose://__`PING_KEY`__/__`SLUG`__*                                                               |

## Email Services

| Service                 | URL format                                                                                                                                                                          |
|-------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| [Email](../email/smtp/) | *smtp://[__`USERNAME`__[:__`PASSWORD`__]@]__`HOST`__[:__`PORT`__]/?fromaddress=__`FROM_ADDRESS`__&toaddresses=__`TO_ADDRESS_1`__[,__`TO_ADDRESS_2`__,...][&__`QUERY_PARAMETERS`__]* |

## SMS Services

| Service                  | URL format                                                                                                |
|--------------------------|-----------------------------------------------------------------------------------------------------------|
| [Faraz SMS](../sms/farazsms/) | *farazsms://__`API_KEY`__@__`LINE_NUMBER`__/__`RECIPIENT_1`__[/__`RECIPIENT_2`__/...]* |
| [Twilio](../sms/twilio/) | *twilio://__`ACCOUNT_SID`__:__`AUTH_TOKEN`__@__`FROM_NUMBER`__/__`TO_NUMBER_1`__[/__`TO_NUMBER_2`__/...]* |

## Specialized Services

| Service                                    | Description                                                  |
|--------------------------------------------|--------------------------------------------------------------|
| [Generic Webhook](../specialized/generic/) | Sends notifications directly to a webhook                    |
| [Logger](../specialized/logger/)           | Writes a notification to a configured Go `log.Logger`        |
| [Notifiarr](../specialized/notifiarr/)     | Sends notifications to Notifiarr for media server management |

## Lists

Settings that take a list, such as Telegram's `chats` or the recipients in a Signal or Twilio URL path, leave out empty entries.
A trailing comma, a doubled comma, or an empty path segment adds nothing, so `chats=@alerts,` sends to `@alerts` alone.
A list whose entries are all empty counts as left out.
