---
title: "Using the Shoutrrr Package"
linkTitle: "Go Package"
weight: 4
---

## Overview

The Shoutrrr Go package (`github.com/nicholas-fedor/shoutrrr`) enables sending notifications to various services (e.g., `discord`, `slack`, `telegram`, `smtp`, etc.) using service URLs. It provides two primary methods: a direct `Send` function for simple use cases and a `Sender` struct for advanced scenarios with multiple URLs, message queuing, and parameter customization.

### Minimum Supported Go Version

Projects importing Shoutrrr are expected to follow the latest Go minor and/or patch semantic versions; ergo, Shoutrrr follows the latest minor Go version, i.e. 1.27. (Go refers to minor semantic version releases as major releases.)

Go release information can be reviewed here: <https://go.dev/doc/devel/release>

## Usage

```go {filename="Go Import Statement"}
import "github.com/nicholas-fedor/shoutrrr"
```

The examples send to Slack, Telegram, and Discord.
Replace the following:

- `WEBHOOK_TOKEN`: the part of a Slack webhook URL after `/services/`, with each slash replaced by a hyphen
- `BOT_TOKEN`: the token of a Telegram bot
- `CHANNEL`: the name of a public Telegram channel
- `TOKEN`: the token of a Discord webhook
- `WEBHOOK_ID`: the ID of a Discord webhook

The [service pages](../../services/overview/) show where to find these values.

### Direct Send

Sends a notification to a single service URL.

- **Functions**:
  - `shoutrrr.Send(url string, message string) error`
  - `shoutrrr.SendContext(ctx context.Context, url string, message string, params *types.Params) error`
- **Behavior**: Initializes a service from the provided URL, sends the message within the service's send budget, closes
  the service, and returns any error. A send failure wraps a `*types.TargetError`, which names the service but never
  includes the URL, so it is safe to log. Use `errors.As` to get it. An invalid or unsupported URL returns an ordinary
  wrapped error instead.
- **Parameters**: `Send` takes no parameters. Use `SendContext` to pass parameters such as a title, and to cancel the
  send or bound it with a deadline. `params` may be `nil`.

```go {filename="Send to a Single Slack URL"}
url := "slack://hook:WEBHOOK_TOKEN@webhook"
err := shoutrrr.Send(url, "Hello, Slack!")
if err != nil {
    fmt.Println("Error:", err)
}
```

```go {filename="Send with a Title and a Deadline"}
import (
    "context"
    "fmt"
    "time"

    "github.com/nicholas-fedor/shoutrrr"
    "github.com/nicholas-fedor/shoutrrr/pkg/types"
)

func notify(url string) error {
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    params := types.Params{}
    params.SetTitle("Alert")

    if err := shoutrrr.SendContext(ctx, url, "System alert!", &params); err != nil {
        return fmt.Errorf("sending alert: %w", err)
    }

    return nil
}
```

### Sender

Creates a `Sender` (`*ServiceRouter`) to manage multiple service URLs, support message queuing, and allow parameter customization.

- **Function**: `shoutrrr.CreateSenderWithOptions(opts types.SenderOptions, urls ...string) (*ServiceRouter, error)`.
  `shoutrrr.NewSenderWithOptions` also takes a logger. `CreateSender` and `NewSender` are deprecated.
- **Options**: `types.SenderOptions{}` uses the defaults. `HTTPClient` is injected into HTTP services. `DialContext` is injected into TCP services that implement `types.DialContextSetter`. `shoutrrr.Send` and `shoutrrr.SendContext` cannot take these options.
- **Methods**:
  - `Send(message string, params *types.Params) []error`: Sends a message to all configured services.
  - `SendContext(ctx context.Context, message string, params *types.Params) []error`: Like `Send`, and returns
    when `ctx` is canceled or its deadline passes.
  - `SendItems(items []types.MessageItem, params types.Params) []error`: Sends structured message items to services that support rich formatting.
  - `SendItemsContext(ctx context.Context, items []types.MessageItem, params types.Params) []error`: Like
    `SendItems`, bounded by `ctx`.
  - `SendAsync(message string, params *types.Params) chan error`: Sends a message asynchronously and returns a channel of errors.
  - `Enqueue(message string, v ...any)`: Queues a formatted message for later sending.
  - `Flush(params *types.Params)`: Sends all queued messages and resets the queue.
  - `Close() error`: Closes services that hold resources between sends, such as MQTT connections.
- **Behavior**: Initializes a service for each URL and sends to all of them concurrently. `Send`, `SendContext`,
  `SendItems`, and `SendItemsContext` return one entry per configured URL, in the same order, and the entry is `nil`
  when that send succeeded.

```go {filename="Create Sender with Multiple URLs"}
urls := []string{
    "slack://hook:WEBHOOK_TOKEN@webhook",
    "telegram://BOT_TOKEN@telegram?chats=@CHANNEL",
}
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, urls...)
if err != nil {
    log.Fatal(err)
}
defer sender.Close()

params := types.Params{}
params.SetTitle("Test Notification")
for i, err := range sender.Send("Hello, world!", &params) {
    if err != nil {
        fmt.Printf("Error sending to URL %d: %v\n", i, err)
    }
}
```

### Message Queuing

Allows queuing messages for deferred sending, useful for aggregating notifications during a process.

- Queues messages with `Enqueue` and sends them with `Flush`. Queued messages use the `params` provided during `Flush`.
- `Enqueue` and `Flush` are safe to call from several goroutines. Messages queued while `Flush` sends wait for the next `Flush`.

```go {filename="Queue and Flush Notifications"}
url := "discord://TOKEN@WEBHOOK_ID"
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, url)
if err != nil {
    log.Fatal(err)
}
defer sender.Flush(nil)

sender.Enqueue("Started doing work")
if err := doWork(); err != nil {
    sender.Enqueue("Error: %v", err)
    return
}
sender.Enqueue("Work completed successfully!")
```

### SendItems and RichSender

Sends structured message items to services that support rich formatting.
Services implementing `types.RichSender` receive the full `[]types.MessageItem` slice, preserving level, fields, and file attachments.
Services that do not implement `RichSender` fall back to plain text automatically.

- **Method**: `SendItems(items []types.MessageItem, params types.Params) []error`
- **Behavior**: Dispatches to `ContextAttachmentSender` if available, otherwise `RichSender`, otherwise falls back to `Send` with plain text.

```go {filename="Send Structured Message Items"}
items := []types.MessageItem{
    {Text: "Deployment complete", Level: types.Info},
    {Text: "Rollback available", Level: types.Warning},
}
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, "discord://TOKEN@WEBHOOK_ID")
if err != nil {
    log.Fatal(err)
}
errs := sender.SendItems(items, types.Params{})
```

### Context Propagation

`shoutrrr.SendContext`, `ServiceRouter.SendContext`, and `ServiceRouter.SendItemsContext` take a caller context.
Services that implement `types.ContextSender` or `types.ContextAttachmentSender` receive a context derived from it with
the service's send budget, so cancellation and deadlines stop their requests. For other services, the call returns when
the context ends, and the service's error reports the context's error. `Send` and `SendItems` use a background context.

### Per-Target Errors

`*ServiceRouter.Send`, `SendContext`, `SendItems`, and `SendItemsContext` return one entry per configured URL, in the
order the URLs were given, and the entry is `nil` when that send succeeded. `SendAsync`'s channel receives one result per
service, `nil` for a successful send, in the order the sends finish, and then closes. `Route` and `shoutrrr.SendContext` return a single error. A failed send is a `*types.TargetError`, or wraps
one, so use `errors.As` to get it. Its `URL` field holds the service ID (such as `discord`) and its `Index` field holds
the URL's position. It never contains the service URL, so it is safe to log, and it supports `errors.Unwrap` and
`errors.Is`. Creating a sender and locating a service return ordinary wrapped errors, not a `*types.TargetError`.

```go {filename="Handle Per-Target Errors"}
errs := sender.Send("deploy complete", nil)
for i, err := range errs {
    if err == nil {
        continue
    }
    var targetErr *types.TargetError
    if errors.As(err, &targetErr) {
        log.Printf("failed to send to URL %d (%s): %v", i, targetErr.URL, targetErr.Err)
    }
}
```

### Logging

Services log what they do, such as a warning that a send skips TLS certificate verification.
Every logger in the API is a `types.StdLogger`, which `*log.Logger` satisfies.
`shoutrrr.SetLogger` sets the logger for `Send` and `SendContext`.
`shoutrrr.NewSenderWithOptions`, `router.NewWithOptions`, and `ServiceRouter.SetLogger` set the logger for a sender.
A nil logger discards everything.

Services log leveled records.
Each one has a level, a constant message, and key/value attributes.
A sender adds the service's ID as the `service` attribute.

To keep the levels, pass a `*slog.Logger` through `types.NewSlogLogger`.
Its handler then receives each record, so it filters and formats them.

```go {filename="Log to slog"}
handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})
shoutrrr.SetLogger(types.NewSlogLogger(slog.New(handler)))
```

A plain logger receives each record as one line, in the format of slog's default handler.
It receives every level, because it cannot filter them.

```text {filename="Plain Logger Output"}
WARN sending without TLS service=ntfy
```

`slog.NewLogLogger` also turns a slog handler into a plain logger, but it logs every line at the one level it is given.
Use `types.NewSlogLogger` to keep each record's level.

The `logger` service writes each notification as text, which reaches a plain logger unchanged.
A slog logger receives it as a record at `INFO`.

### Message Levels

Services that support severity or priority can receive a semantic level through the `level` param.
Shoutrrr defines five levels: `Unknown`, `Debug`, `Info`, `Warning`, and `Error`.
The default is `Info`.

```go {filename="Set Message Level"}
params := types.Params{}
params.SetLevel(types.Warning)
params.SetTitle("Disk usage high")
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, "discord://TOKEN@WEBHOOK_ID")
if err != nil {
    log.Fatal(err)
}
errs := sender.Send("Root partition at 92%", &params)
```

### Format Conversion

Converts message bodies between supported formats.

```go {filename="Convert Message Format"}
import "github.com/nicholas-fedor/shoutrrr/pkg/format"

body, err := format.ConvertFormat("Hello **world**", "markdown", "text")
```

Supported conversions: `text` ↔ `markdown` ↔ `html`.

Markdown converts to HTML as [CommonMark](https://commonmark.org/) specifies, with three differences.
A single line break becomes a `<br>` tag.
HTML written in the Markdown is shown as text.
A link or image whose target uses the `javascript`, `vbscript`, `file`, or `data` scheme loses its target. A target that starts `data:image/png;`, `gif;`, `jpeg;`, or `webp;` is kept.

Text converts to CommonMark that reads back with the same words and lines.
Characters that Markdown would read as syntax, such as `*` or a `#` that starts a line, are escaped with a backslash.
Each line keeps its line break.
A paragraph that starts with four spaces or a tab would read as a code block.
Its indentation is cut to at most three spaces.
A service with a Markdown dialect of its own, such as Telegram, needs text escaped by its own rules instead.

HTML converts to text as it displays.
Each paragraph, heading, list item, and table row takes a line of its own.
A list item starts with a dash, or with its number in an ordered list.
A link is followed by its target in parentheses.
An image is replaced by its alt text.

HTML converts to Markdown by the same layout rules, written in CommonMark.
Bold and italic text keep their marks.
Code keeps its backticks.
A `pre` element becomes a fenced code block.
A link becomes a Markdown link.
An image becomes an image link.
A link or image keeps only its text or alt text when its target is relative, such as `/logo.png`, or uses a scheme that a link may not use, such as `javascript`.
A relative target is left out because the Markdown carries no address to resolve it against.
Characters that Markdown would read as syntax are escaped here too.
Table cells are separated by tabs, because CommonMark has no tables.

Markdown converts to text by rendering it to HTML and converting that HTML to text.
Underscores inside a word, as in `my_container_name`, stay as written.
Asterisks inside a word mark emphasis, as CommonMark specifies.
Write `2\*3\*4` to keep them.

### Service Discovery

Enumerates or checks available notification services without constructing a router.

```go {filename="Discover Available Services"}
import "github.com/nicholas-fedor/shoutrrr/pkg/services"

for _, schema := range services.SupportedSchemas() {
    fmt.Println(schema)
}

if services.SupportsSchema("discord") {
    // ...
}
```

## Examples

### Send with Parameters and Error Handling

```go {filename="Send with Title and Error Handling"}
url := "discord://TOKEN@WEBHOOK_ID"
params := types.Params{}
params.SetTitle("Alert")
if err := shoutrrr.SendContext(context.Background(), url, "System alert!", &params); err != nil {
    fmt.Println("Error:", err)
}
```

```text {filename="Expected Output (Success)"}
(No output on success)
```

```text {filename="Expected Output (Error)"}
Error: sending message: discord: <the service's error>
```

### Send to Multiple Services with Queuing

```go {filename="Queue Messages for Multiple Services"}
urls := []string{
    "slack://hook:WEBHOOK_TOKEN@webhook",
    "discord://TOKEN@WEBHOOK_ID",
}
sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{}, urls...)
if err != nil {
    log.Fatal(err)
}
start := time.Now()
params := types.Params{}
params.SetTitle("Task Summary")
defer sender.Flush(&params)
sender.Enqueue("Task started")
time.Sleep(time.Second)
sender.Enqueue("Task finished in %v", time.Now().Sub(start))
```

```text {filename="Expected Output (Success)"}
(No output on success)
```

```text {filename="Expected Output (Invalid URL)"}
2026/10/10 12:00:00 creating sender: error initializing router services: URL 0: slack: invalid slack token format
```

## Notes

- **Error Handling**: `shoutrrr.Send` and `shoutrrr.SendContext` return a single error. `Sender.Send`, `SendContext`,
  `SendItems`, and `SendItemsContext` return one entry per URL, `nil` on success, so check each entry rather than the
  length of the slice. A failed send is or wraps a `*types.TargetError` naming the service, never its URL, so use
  `errors.As` to get it. Creating a sender and locating a service return ordinary wrapped errors.
- **Uninitialized Services**: A service created directly from its package, without the router, returns
  `types.ErrServiceNotInitialized` from every send made before `Initialize` runs, so use `errors.Is` to check for it.
- **Parameters**: `params` is a `*types.Params` value for `Send`, `SendContext`, `SendAsync`, and `Flush`, including
  `shoutrrr.SendContext`. `SendItems` accepts `types.Params` by value. Use setter methods such as `SetTitle`, `SetMessage`, `SetLevel`, and `SetTimestamp` to configure service-specific options. Use `shoutrrr docs` to view supported parameters for each service.
  The params `title`, `message`, `level`, and `timestamp` are reserved.
  Every service accepts them, and one without a use for them ignores them.
  The `timestamp` value is a Unix time in seconds.
- **Timeouts**: The default is 10 seconds per service. A longer service timeout extends that service. A positive `SenderOptions.Timeout` is the exact fixed timeout for every service.
  When a service runs out of time, the router waits up to half a second more for the service's own error and includes it.
  The error matches `router.ErrServiceTimeout`.
- **Duplicate URLs**: A `Sender` sends to every URL it is given, including duplicates. The CLI's `send` command removes
  duplicate URLs before sending.
