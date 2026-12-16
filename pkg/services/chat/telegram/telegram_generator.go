package telegram

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/prompt"
	"github.com/nicholas-fedor/shoutrrr/internal/transport"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Generator facilitates Telegram-specific URL generation via user interaction.
type Generator struct {
	// Reader supplies the user's answers, or os.Stdin when nil.
	Reader io.Reader
	// Writer receives the prompts and progress, or os.Stdout when nil.
	Writer io.Writer
	// client calls the Bot API with the token the user entered.
	client *apiClient
	// botName is the bot's username, shown in the prompts.
	botName string
	// chats holds the IDs of the selected chats.
	chats []string
	// chatNames holds the display name of each selected chat.
	chatNames []string
	// chatTypes holds the type of each selected chat, such as private.
	chatTypes []string
	// done reports that the user has finished selecting chats.
	done bool
}

// Polling settings for the generator's getUpdates requests.
const (
	// updatesLimit is the most updates to retrieve per call.
	updatesLimit = 10
	// updatesTimeout is how many seconds each call long polls for updates.
	updatesTimeout = 120
	// pollTimeoutMargin is how long the generator's HTTP client waits beyond the
	// long poll for Telegram to answer.
	pollTimeoutMargin = 10 * time.Second
	// generatorHTTPTimeout outlasts the long poll, so an idle poll ends with an
	// empty response from Telegram instead of a client timeout.
	generatorHTTPTimeout = updatesTimeout*time.Second + pollTimeoutMargin
)

// Property keys the generator reads.
const (
	// propToken is the key of the bot token property.
	propToken = "token"
	// propAPIURL is the key of the Bot API server property.
	propAPIURL = "apiurl"
	// propSkipTLSVerify is the key of the certificate verification property.
	propSkipTLSVerify = "skiptlsverify"
)

// Errors returned by the generator.
var (
	// ErrNoChatsSelected indicates that no chats were selected during generation.
	ErrNoChatsSelected = errors.New("no chats were selected")
)

// Generate creates a Telegram Shoutrrr configuration from user dialog input.
//
// It asks for the bot token, then listens for messages to the bot and offers each
// chat they come from. Generation stops before contacting Telegram when the input
// ends before a token is given.
//
// Parameters:
//   - service: a Telegram service, the only service the generator configures.
//   - props: the token, apiurl, and skiptlsverify properties, keyed in any case.
//     A token property answers the token question. An apiurl property sets the
//     Bot API server to talk to and to store in the configuration. A
//     skiptlsverify property skips verifying that server's certificate, and is
//     stored too.
//   - args: none are read.
//
// Returns:
//   - types.ServiceConfig: the Telegram configuration.
//   - error: before anything is asked, an error wrapping
//     [types.ErrUnsupportedService] for a service other than Telegram, one
//     wrapping [types.ErrInvalidArgs] for any argument, or one wrapping
//     [types.ErrInvalidProp] for another property or one given in two
//     spellings. The property error also wraps
//     [ErrInvalidAPIURL] for an apiurl that is not an http or https URL.
//     It wraps [format.ErrInvalidBoolValue] for a skiptlsverify that is not a
//     boolean. Otherwise an error wrapping [prompt.ErrInputClosed] or the read error
//     when no token was read, a Telegram API error, an error wrapping the read
//     error when reading an answer fails while selecting chats, or
//     [ErrNoChatsSelected].
func (g *Generator) Generate(
	service types.Service,
	props map[string]string,
	args []string,
) (types.ServiceConfig, error) {
	if !g.Supports(service) {
		return &Config{}, fmt.Errorf("%w: it configures telegram only", types.ErrUnsupportedService)
	}

	if err := prompt.KnownArgs(args, g.MaxArgs()); err != nil {
		return &Config{}, err
	}

	var config Config

	props, err := prompt.KnownProps(props, propToken, propAPIURL, propSkipTLSVerify)
	if err != nil {
		return &Config{}, err
	}

	// An apiurl property selects a Bot API server other than api.telegram.org.
	apiURL := props[propAPIURL]
	if err := validateAPIURL(apiURL); err != nil {
		return &Config{}, fmt.Errorf("%w: %s: %w", types.ErrInvalidProp, propAPIURL, err)
	}

	// A skiptlsverify property skips verifying the Bot API server's
	// certificate, such as that of a proxy in front of a self-hosted server.
	skipTLSVerify := false

	if value, set := props[propSkipTLSVerify]; set {
		parsed, ok := format.ParseBool(value, false)
		if !ok {
			return &Config{}, fmt.Errorf("%w: %s %q: %w",
				types.ErrInvalidProp, propSkipTLSVerify, value, format.ErrInvalidBoolValue)
		}

		skipTLSVerify = parsed
	}

	dialog := prompt.NewDialog(g.Reader, g.Writer, props)

	dialog.Writelnf(
		"To start we need your bot token. If you haven't created a bot yet, you can use this link:",
	)
	dialog.Writelnf("  %v", format.ColorizeLink("https://t.me/botfather?start"))
	dialog.Writelnf("")

	token, err := dialog.QueryString(
		"Enter your bot token:",
		checkToken,
		propToken,
	)
	if err != nil {
		return &Config{}, fmt.Errorf("reading the bot token: %w", err)
	}

	// A nil round tripper keeps the default transport.
	var roundTripper http.RoundTripper

	if skipTLSVerify {
		dialog.Writelnf("Skipping TLS certificate verification of the Bot API server.")

		roundTripper = transport.New(transport.InsecureTLSConfig(""))
	}

	dialog.Writelnf("Fetching bot info...")

	// Fetch the bot info with the default timeout, and switch to a client that
	// outlasts the long poll only once polling starts. Both refuse a redirect
	// to another host, which would carry the bot token in the request path.
	g.client = &apiClient{
		httpClient: httpclient.NewClient(roundTripper, defaultHTTPTimeout),
		token:      token,
		apiURL:     apiURL,
	}

	botInfo, err := g.client.getMe()
	if err != nil {
		return &Config{}, err
	}

	g.botName = botInfo.Username

	dialog.Writelnf("")
	dialog.Writelnf(
		"Okay! %v will listen for any messages in PMs and group chats it is invited to.",
		format.ColorizeString("@", g.botName),
	)

	g.client.httpClient = httpclient.NewClient(roundTripper, generatorHTTPTimeout)
	g.done = false
	lastUpdate := 0

	// readErr is why reading an answer about more chats failed, if it did.
	var readErr error

	for !g.done {
		dialog.Writelnf("Waiting for messages to arrive...")

		updates, err := g.client.getUpdates(
			lastUpdate,
			updatesLimit,
			updatesTimeout,
			nil,
		)
		if err != nil {
			return &Config{}, err
		}

		// If no updates were retrieved, prompt user to continue
		promptDone := len(updates) == 0

		for _, update := range updates {
			lastUpdate = update.UpdateID + 1

			switch {
			case update.Message != nil || update.ChannelPost != nil:
				message := update.Message
				if update.ChannelPost != nil {
					message = update.ChannelPost
				}

				chat := message.Chat

				source := message.Chat.Name()
				if message.From != nil {
					source = "@" + message.From.Username
				}

				dialog.Writelnf("Got Message '%v' from %v in %v chat %v",
					format.ColorizeString(message.Text),
					format.ColorizeProp(source),
					format.ColorizeEnum(chat.Type),
					format.ColorizeNumber(chat.ID))
				dialog.Writelnf("%s", g.addChat(chat))
				// Another chat was added, prompt user to continue
				promptDone = true

			case update.ChatMemberUpdate != nil:
				cmu := update.ChatMemberUpdate
				oldStatus := cmu.OldChatMember.Status
				newStatus := cmu.NewChatMember.Status
				dialog.Writelnf(
					"Got a bot chat member update for %v, status was changed from %v to %v",
					format.ColorizeProp(cmu.Chat.Name()),
					format.ColorizeEnum(oldStatus),
					format.ColorizeEnum(newStatus),
				)

			default:
				dialog.Writelnf("Got unknown Update. Ignored!")
			}
		}

		if promptDone {
			dialog.Writelnf("")

			more, err := dialog.QueryBool(
				fmt.Sprintf("Got %v chat ID(s) so far. Want to add some more?",
					format.ColorizeNumber(len(g.chats))),
				"",
			)

			// Input that ends finishes the selection with the chats chosen so
			// far, as piped answers expect. A failed read fails the generation
			// once the updates are acknowledged.
			if err != nil && !errors.Is(err, prompt.ErrInputClosed) {
				readErr = err
			}

			g.done = !more
		}
	}

	dialog.Writelnf("")
	dialog.Writelnf("Cleaning up the bot session...")

	// Notify API that we got the updates
	if _, err = g.client.getUpdates(lastUpdate, 0, 0, nil); err != nil {
		dialog.Writelnf(
			"Failed to mark last updates as received: %v",
			format.ColorizeError(err),
		)
	}

	if readErr != nil {
		return &Config{}, fmt.Errorf("selecting chats: %w", readErr)
	}

	if len(g.chats) < 1 {
		return nil, ErrNoChatsSelected
	}

	dialog.Writelnf("Selected chats:")

	for i, id := range g.chats {
		name := g.chatNames[i]
		chatType := g.chatTypes[i]
		dialog.Writelnf(
			"  %v (%v) %v",
			format.ColorizeNumber(id),
			format.ColorizeEnum(chatType),
			format.ColorizeString(name),
		)
	}

	dialog.Writelnf("")

	config = Config{
		Notification:  true,
		Token:         token,
		Chats:         g.chats,
		APIURL:        apiURL,
		SkipTLSVerify: skipTLSVerify,
	}

	return &config, nil
}

// MaxArgs returns the most arguments [Generator.Generate] reads, which is none.
//
// Returns:
//   - int: the most arguments.
func (g *Generator) MaxArgs() int {
	return 0
}

// Supports reports whether the generator can build a config for the service.
// It builds Telegram configs only.
//
// Parameters:
//   - service: the service to check.
//
// Returns:
//   - bool: true for a Telegram service.
func (g *Generator) Supports(service types.Service) bool {
	_, ok := service.(*Service)

	return ok
}

// addChat adds a chat to the selected chats unless it is already selected.
//
// Parameters:
//   - chat: the chat a message or member update came from.
//
// Returns:
//   - string: a message for the user saying whether the chat was added.
func (g *Generator) addChat(chat *Chat) string {
	chatID := strconv.FormatInt(chat.ID, 10)
	name := chat.Name()

	if slices.Contains(g.chats, chatID) {
		return fmt.Sprintf("chat %v is already selected!", format.ColorizeString(name))
	}

	g.chats = append(g.chats, chatID)
	g.chatNames = append(g.chatNames, name)
	g.chatTypes = append(g.chatTypes, chat.Type)

	return fmt.Sprintf("Added new chat %v!", format.ColorizeString(name))
}
