package telegram

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/transport"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/generator"
)

// Generator facilitates Telegram-specific URL generation via user interaction.
type Generator struct {
	// Reader supplies the user's answers, or os.Stdin when nil.
	Reader io.Reader
	// Writer receives the prompts and progress, or os.Stdout when nil.
	Writer io.Writer
	// userDialog asks the questions and reads the answers.
	userDialog *generator.UserDialog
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
	// UpdatesLimit is the most updates to retrieve per call.
	UpdatesLimit = 10
	// UpdatesTimeout is how many seconds each call long polls for updates.
	UpdatesTimeout = 120
	// pollTimeoutMargin is how long the generator's HTTP client waits beyond the
	// long poll for Telegram to answer.
	pollTimeoutMargin = 10 * time.Second
	// generatorHTTPTimeout outlasts the long poll, so an idle poll ends with an
	// empty response from Telegram instead of a client timeout.
	generatorHTTPTimeout = UpdatesTimeout*time.Second + pollTimeoutMargin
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
//   - props: optional answers, such as the token, used instead of prompting.
//     An apiurl property sets the Bot API server to talk to and to store in
//     the configuration. A skiptlsverify property skips verifying that
//     server's certificate, and is stored too.
//
// Returns:
//   - types.ServiceConfig: the Telegram configuration.
//   - error: an error wrapping [generator.ErrInputClosed] when no token was read,
//     [ErrInvalidAPIURL], an error wrapping [format.ErrInvalidBoolValue] for an
//     invalid skiptlsverify property, a Telegram API error, or
//     [ErrNoChatsSelected].
func (g *Generator) Generate(
	_ types.Service,
	props map[string]string,
	_ []string,
) (types.ServiceConfig, error) {
	var config Config

	if g.Reader == nil {
		g.Reader = os.Stdin
	}

	if g.Writer == nil {
		g.Writer = os.Stdout
	}

	g.userDialog = generator.NewUserDialog(g.Reader, g.Writer, props)
	userDialog := g.userDialog

	userDialog.Writelnf(
		"To start we need your bot token. If you haven't created a bot yet, you can use this link:",
	)
	userDialog.Writelnf("  %v", format.ColorizeLink("https://t.me/botfather?start"))
	userDialog.Writelnf("")

	token := userDialog.QueryString(
		"Enter your bot token:",
		generator.ValidateFormat(IsTokenValid),
		"token",
	)
	if err := userDialog.Err(); err != nil {
		return &Config{}, fmt.Errorf("reading the bot token: %w", err)
	}

	// An apiurl property selects a Bot API server other than api.telegram.org.
	apiURL := props["apiurl"]
	if err := validateAPIURL(apiURL); err != nil {
		return &Config{}, err
	}

	// A skiptlsverify property skips verifying the Bot API server's
	// certificate, such as that of a proxy in front of a self-hosted server.
	skipTLSVerify := false

	if value, set := props["skiptlsverify"]; set {
		parsed, ok := format.ParseBool(value, false)
		if !ok {
			return &Config{}, fmt.Errorf("skiptlsverify %q: %w", value, format.ErrInvalidBoolValue)
		}

		skipTLSVerify = parsed
	}

	// A nil round tripper keeps the default transport.
	var roundTripper http.RoundTripper

	if skipTLSVerify {
		userDialog.Writelnf("Skipping TLS certificate verification of the Bot API server.")

		roundTripper = transport.New(transport.InsecureTLSConfig(""))
	}

	userDialog.Writelnf("Fetching bot info...")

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

	userDialog.Writelnf("")
	userDialog.Writelnf(
		"Okay! %v will listen for any messages in PMs and group chats it is invited to.",
		format.ColorizeString("@", g.botName),
	)

	g.client.httpClient = httpclient.NewClient(roundTripper, generatorHTTPTimeout)
	g.done = false
	lastUpdate := 0

	for !g.done {
		userDialog.Writelnf("Waiting for messages to arrive...")

		updates, err := g.client.getUpdates(
			lastUpdate,
			UpdatesLimit,
			UpdatesTimeout,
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

				userDialog.Writelnf("Got Message '%v' from %v in %v chat %v",
					format.ColorizeString(message.Text),
					format.ColorizeProp(source),
					format.ColorizeEnum(chat.Type),
					format.ColorizeNumber(chat.ID))
				userDialog.Writelnf(g.addChat(chat))
				// Another chat was added, prompt user to continue
				promptDone = true

			case update.ChatMemberUpdate != nil:
				cmu := update.ChatMemberUpdate
				oldStatus := cmu.OldChatMember.Status
				newStatus := cmu.NewChatMember.Status
				userDialog.Writelnf(
					"Got a bot chat member update for %v, status was changed from %v to %v",
					format.ColorizeProp(cmu.Chat.Name()),
					format.ColorizeEnum(oldStatus),
					format.ColorizeEnum(newStatus),
				)

			default:
				userDialog.Writelnf("Got unknown Update. Ignored!")
			}
		}

		if promptDone {
			userDialog.Writelnf("")

			g.done = !userDialog.QueryBool(
				fmt.Sprintf("Got %v chat ID(s) so far. Want to add some more?",
					format.ColorizeNumber(len(g.chats))),
				"",
			)
		}
	}

	userDialog.Writelnf("")
	userDialog.Writelnf("Cleaning up the bot session...")

	// Notify API that we got the updates
	if _, err = g.client.getUpdates(lastUpdate, 0, 0, nil); err != nil {
		g.userDialog.Writelnf(
			"Failed to mark last updates as received: %v",
			format.ColorizeError(err),
		)
	}

	if len(g.chats) < 1 {
		return nil, ErrNoChatsSelected
	}

	userDialog.Writelnf("Selected chats:")

	for i, id := range g.chats {
		name := g.chatNames[i]
		chatType := g.chatTypes[i]
		userDialog.Writelnf(
			"  %v (%v) %v",
			format.ColorizeNumber(id),
			format.ColorizeEnum(chatType),
			format.ColorizeString(name),
		)
	}

	userDialog.Writelnf("")

	config = Config{
		Notification:  true,
		Token:         token,
		Chats:         g.chats,
		APIURL:        apiURL,
		SkipTLSVerify: skipTLSVerify,
	}

	return &config, nil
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
