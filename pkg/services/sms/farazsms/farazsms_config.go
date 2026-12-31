package farazsms

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Scheme is the identifying part of this service's configuration URL.
const Scheme = "farazsms"

// Config for the Faraz SMS notification service.
type Config struct {
	// APIKey authenticates requests with the Api-Key header. It is the user of the service URL.
	APIKey string `desc:"Faraz SMS API key" required:"" sensitive:"true" url:"user"`
	// LineNumber is the sender line, taken from the host of the service URL.
	LineNumber string `desc:"Sender line number" required:"" url:"host"`
	// Recipients holds the recipient phone numbers, one per segment of the service URL path.
	Recipients []string `desc:"Recipient phone number(s)" required:"" url:"path"`
	// Title is prepended to the message on its own line when it is not empty.
	Title string `default:"" desc:"Notification title" key:"title" optional:""`
	// NumberFormat is sent as number_format. It is english or persian.
	NumberFormat string `default:"english" desc:"Digit format, english or persian" key:"numberformat" optional:""`
	// Pattern is an optional pattern code. When it is set, each recipient is sent through the pattern endpoint.
	Pattern string `default:"" desc:"Optional pattern code" key:"pattern" optional:""`
	// Attribute is the pattern attribute that receives the message. It is used only with Pattern.
	Attribute string `default:"message" desc:"Pattern attribute that receives the message" key:"attribute" optional:""`
}

// phoneReplacer strips common formatting characters from phone numbers.
var phoneReplacer = strings.NewReplacer(
	" ", "",
	"-", "",
	"(", "",
	")", "",
	".", "",
)

// Enums returns the fields that should use a corresponding EnumFormatter to Print/Parse their values.
//
// Returns:
//   - map[string]types.EnumFormatter: an empty map, since Faraz SMS has no enum fields.
func (*Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{}
}

// GetURL returns a URL representation of its current field values.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates the Config from a URL representation of its field values.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from [Config.setURL].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	path, rawPath := serviceurl.JoinEscapedPath(c.Recipients)

	return &url.URL{
		Scheme:     Scheme,
		User:       url.User(c.APIKey),
		Host:       c.LineNumber,
		Path:       path,
		RawPath:    rawPath,
		ForceQuery: true,
		RawQuery:   format.BuildQuery(resolver),
	}
}

func (c *Config) setURL(resolver types.ConfigQueryResolver, serviceURL *url.URL) error {
	if serviceURL.User != nil {
		c.APIKey = serviceURL.User.Username()
	}

	c.LineNumber = serviceURL.Host
	c.Recipients = parseRecipients(serviceURL.EscapedPath())

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// prepare normalizes recipients and checks required fields.
func (c *Config) prepare() error {
	c.LineNumber = strings.TrimSpace(c.LineNumber)
	c.Recipients = normalizeRecipients(c.Recipients)
	c.NumberFormat = strings.ToLower(strings.TrimSpace(c.NumberFormat))
	if c.NumberFormat == "" {
		c.NumberFormat = "english"
	}
	c.Attribute = strings.TrimSpace(c.Attribute)
	if c.Attribute == "" {
		c.Attribute = "message"
	}
	c.Pattern = strings.TrimSpace(c.Pattern)

	if c.APIKey == "" {
		return ErrAPIKeyMissing
	}

	if c.LineNumber == "" {
		return ErrLineNumberMissing
	}

	if err := serviceurl.ValidateHostToken(c.LineNumber); err != nil {
		return fmt.Errorf("line number: %w", err)
	}

	if len(c.Recipients) == 0 {
		return ErrRecipientsMissing
	}

	if c.NumberFormat != "english" && c.NumberFormat != "persian" {
		return ErrInvalidNumberFormat
	}

	return nil
}

func (c *Config) messageBody(message string) (string, error) {
	body := msgtext.Titled(c.Title, message)
	if strings.TrimSpace(body) == "" {
		return "", ErrMessageMissing
	}

	return body, nil
}

func (c *Config) usesPattern() bool {
	return c.Pattern != ""
}

func (c *Config) sendBudget() int {
	if c.usesPattern() {
		return len(normalizeRecipients(c.Recipients))
	}

	return 1
}

func normalizeRecipients(numbers []string) []string {
	var result []string

	for i, number := range numbers {
		normalized := phoneReplacer.Replace(strings.TrimSpace(number))

		if result == nil {
			if normalized == number && normalized != "" {
				continue
			}

			result = make([]string, i, len(numbers))
			copy(result, numbers[:i])
		}

		if normalized != "" {
			result = append(result, normalized)
		}
	}

	if result == nil {
		return numbers
	}

	return result
}

func parseRecipients(escapedPath string) []string {
	trimmed := strings.TrimPrefix(escapedPath, "/")
	if trimmed == "" {
		return nil
	}

	return serviceurl.SplitEscapedPath(trimmed)
}
