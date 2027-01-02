---
title: "Generate"
---

## Overview

The `generate` command builds a service URL by asking for each setting the service needs, or by taking the settings from properties.
The finished URL is printed to stdout on its own, where a script can capture it.

## Usage

```bash {filename="Generate Command Syntax"}
shoutrrr generate [FLAGS] [SERVICE] [GENERATOR] [GENERATOR ARGS...]
```

| Flag                         | Description                                                                                                                                                                                              |
|------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `-g, --generator string`     | Specifies the generator to use (e.g., `basic`, `oauth2`, `telegram`). Defaults to a service-specific generator if available, or `basic` otherwise.                                                       |
| `-p, --property stringArray` | Provides configuration properties in `key=value` format (e.g., `token=abc123`). Multiple properties can be specified by repeating the flag. One without a key or `=`, or a key given twice, is an error. |
| `-s, --service string`       | Specifies the notification service to generate a URL for (e.g., `discord`, `smtp`, `telegram`). Can also be provided as a positional argument.                                                           |
| `-x, --show-sensitive`       | Displays sensitive data (e.g., tokens, passwords) in the generated URL. By default, sensitive fields are masked with `REDACTED` for security.                                                            |

> [!NOTE]
> Positional arguments fill the `SERVICE` and then the `GENERATOR`, skipping any of them already given with `-s` or `-g`. For example, `generate smtp oauth2` and `generate -s smtp oauth2` both select the `oauth2` generator. Any remaining arguments are passed to the generator, such as the credentials file for `oauth2`. Without a generator, the command uses the service's own generator when it has one. Otherwise it uses the `basic` generator. Flags can also be set with `SHOUTRRR_` environment variables, as listed in the [CLI overview](../#environment-variables).

### Output

- The URL alone goes to stdout. The prompts and progress go to stderr.
- A missing or unknown service or generator fails before any prompt with an error that lists the available ones.
- A generator that does not build URLs for the service fails before any prompt with exit code `64`, such as `oauth2` for any service but `smtp`.
- A property the generator does not read fails before any prompt with exit code `64`. So do two properties that name the same setting. So does a value the generator cannot use for a setting it does not ask about. So does a generator argument that is missing or that the generator does not read.
- A property that answers a question is checked like a typed answer. An invalid one is reported and the question is asked again.
- A finished URL that the service rejects is not printed. The command fails with the reason on stderr and exit code `78`. One example is a Pushover priority outside -2 to 2.
- Pressing Ctrl-C at a prompt ends the command with exit code `130`.
- See the [CLI overview](../#exit-codes) for the other exit codes.

### Generators

#### Basic

The default generator that dynamically prompts for service configuration fields.

- Builds a URL for any service.
- Inspects service struct tags (`key`, `desc`, `default`) to generate prompts, in alphabetical order of the field names.
- Reads each answer as a service URL reads the field. An enum field takes one of its names. A number may use a `0x` or `#` prefix for base 16. The generator reports an invalid answer and asks for the field again until it gets a valid one. Input that ends first fails the generation.
- Takes a field's default for a blank answer and asks again when a required field is left blank. When input ends, an optional field takes its default. A required field without a value then fails the generation.
- Integrates with `-p` properties to skip prompts for prefilled fields. A property names its field by one of the field's URL query keys or by the field's name, in any case. A property answers its field even when empty. The generator reports a property whose value is invalid and prompts for the field instead.
- Asks for the webhook address of the [Generic service](../../../services/specialized/generic/#generating-a-url) last, as `WebhookURL`. The `webhookurl` property answers it. Its scheme and the settings in its query replace the answers before it.
- Fails before asking anything when a property names no field, or when two properties name the same field.
- Reads no arguments. Any argument fails before anything is asked.

```bash
shoutrrr generate discord -g basic
```

#### OAuth2

Specialized generator for OAuth2 authentication in SMTP services.

- Builds SMTP URLs only. Any other service fails before anything is asked.
- Supports JSON credential files (specified as a positional argument after the service and generator) or interactive prompts for details like Client ID, Client Secret, and Auth URL. The `gmail` provider requires a credentials file.
- Checks the SMTP host and the OAuth2 settings before the authorization. One that the SMTP service rejects fails, such as a host that includes a port or a token URL that is neither HTTPS nor on localhost.
- Prints an authorization URL and exchanges the code the provider returns for tokens, with PKCE.
- Receives the browser's redirect on a local server when the redirect URL is on the loopback interface, such as `http://127.0.0.1` or `http://localhost`, and picks a free port when the URL names none.
- Accepts the redirect address or the code pasted on the terminal instead, for a browser on another machine or a redirect URL elsewhere.
- Uses a loopback redirect on `127.0.0.1` with the `gmail` provider when the credentials file's first redirect is empty or the out-of-band one, which Google rejects.
- Falls back to the paste prompt when it cannot listen on a loopback redirect's address, for example because another program holds its port.
- Stores the refresh token with the client ID, client secret, and token URL, which lets the SMTP service [get a current access token](../../../services/email/smtp/#oauth2-token-refresh) for each send.
- Requests offline access with the consent prompt from Google with the `gmail` provider, which lets Google return a refresh token.
- Falls back to the access token as the password when the provider returns no refresh token, and warns that the URL stops working when that token expires.
- Asks for the sender's e-mail address again until it is a valid one.
- Configures Gmail-specific defaults (port 587, STARTTLS, sender email as `FromAddress` and `ToAddresses`).
- Reads one property, `provider`, in any case. Its value `gmail`, also in any case, selects Google. Any other value or property fails before anything is asked.
- Reads at most one argument, the credentials or settings file. The `gmail` provider fails without it before anything is asked.

```bash
shoutrrr generate smtp oauth2 -p provider=gmail credentials.json
```

#### Telegram

Interactive generator tailored for Telegram bot and chat configuration.

- Builds Telegram URLs only. Any other service fails before anything is asked.
- Prompts for bot token (from `@BotFather`) and fetches bot info.
- Listens for real-time messages to collect chat IDs (PMs, groups, channels).
- Supports dynamic chat addition via user interaction.
- Generates URL with token and selected chat IDs.
- Reads the properties `token`, `apiurl`, and `skiptlsverify`, in any case. Any other property fails before anything is asked. So does an `apiurl` that is not an http or https URL, or a `skiptlsverify` that is not a boolean.
- Reads no arguments. Any argument fails before anything is asked.

```bash
shoutrrr generate telegram -g telegram
```

### Properties

Properties prefill configuration fields, reducing or eliminating interactive prompts.
For example, `-p token=abc123` sets the token field without prompting.
The [basic generator](#basic) reads `token` below as Discord's field name and `thread_id` as its URL query key.

```bash
shoutrrr generate discord -p token=abc123 -p thread_id=1234567890
```

### Services

Services like `telegram` and `smtp` (with `oauth2`) use specialized generators for a tailored experience, while others use the `basic` generator.

```bash
shoutrrr generate -s discord
```

### Show Sensitive

Use this flag to view the full URL, including sensitive fields like tokens or passwords, for debugging or verification.

```bash
shoutrrr generate smtp oauth2 -x -p provider=gmail credentials.json
```

## Examples

The examples show the answers typed at each prompt.
The last block of each example is the URL printed to stdout.
Replace the following:

- `BOT_TOKEN`: the token of a Telegram bot
- `TOKEN`: the token of a Discord webhook
- `WEBHOOK_ID`: the ID of a Discord webhook

<!-- markdownlint-disable -->
### Generate a Telegram URL with the Telegram Generator
```bash
shoutrrr generate telegram -g telegram
```

```text
Generating a URL for telegram with the telegram generator
To start we need your bot token. If you haven't created a bot yet, you can use this link:
  https://t.me/botfather?start

Enter your bot token: BOT_TOKEN
Fetching bot info...

Okay! @MyBot will listen for any messages in PMs and group chats it is invited to.
Waiting for messages to arrive...
Got Message 'Hello' from @User in private chat -100123456789
Added new chat User!
Got 1 chat ID(s) so far. Want to add some more? No
```

```text
Cleaning up the bot session...
Selected chats:
  -100123456789 (private) User

telegram://REDACTED@telegram?chats=-100123456789
```

Sensitive values are masked by default. Add `-x` to show the full URL.

### Generate a Discord URL with the Basic Generator

```bash
shoutrrr generate discord
```

```text
Generating a URL for discord with the basic generator

Avatar:
Color[0x50D9ff]:
ColorDebug[0x7b00ab]:
ColorError[0xd60510]:
ColorInfo[0x2488ff]:
ColorWarn[0xffc441]:
JSON[No]:
Mentions:
SplitLines[Yes]:
ThreadID:
ThreadName:
Title:
Token: TOKEN
Username:
WebhookID: WEBHOOK_ID
```

```text
discord://REDACTED@WEBHOOK_ID?color=0x50d9ff
```

### Generate an SMTP URL with the OAuth2 Generator for Gmail

```bash
shoutrrr generate smtp oauth2 -p provider=gmail credentials.json
```

```text
Generating a URL for smtp with the oauth2 generator

Open the following URL in a browser to authorize Shoutrrr:
https://accounts.google.com/o/oauth2/auth?...

Waiting for the browser to return to http://127.0.0.1:53682.
For a browser on another machine, paste the address it was sent to or the code it shows:
Enter sender e-mail: user@example.com
```

```text
smtp://user%40example.com@smtp.gmail.com:587/?auth=OAuth2&clienthost=localhost&encryption=Auto&fromaddress=user%40example.com&fromname=Shoutrrr&subject=&toaddresses=user%40example.com&usehtml=Yes&usestarttls=Yes&timeout=10s&clientid=1234.apps.googleusercontent.com&clientsecret=REDACTED&refreshtoken=REDACTED&tokenurl=https%3A%2F%2Foauth2.googleapis.com%2Ftoken
```
<!-- markdownlint-restore -->
