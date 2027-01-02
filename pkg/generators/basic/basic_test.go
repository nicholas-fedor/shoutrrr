package basic

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"text/template"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/prompt"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// mockConfig implements types.ServiceConfig.
type mockConfig struct {
	Host string `default:"localhost" key:"host"`
	Port int    `default:"8080"      key:"port" required:"true"`
	url  *url.URL
}

// mockServiceConfig is a test implementation of Service.
type mockServiceConfig struct {
	Config *mockConfig
}

// mockServiceNilConfig is a test service with nil Config field (simulating uninitialized service).
type mockServiceNilConfig struct {
	Config *mockConfig // nil by default
}

// mockServiceWithoutConfig is a test service without a Config field.
type mockServiceWithoutConfig struct{}

// deprecatedFieldConfig has a deprecated field that the generator must not
// prompt for. Its embedded config provides the service config methods.
type deprecatedFieldConfig struct {
	mockConfig

	// Name is the field that replaces OldName.
	Name string `key:"name"`
	// OldName is deprecated, and would be required if it were prompted for.
	OldName string `deprecated:"Name"`
}

// answerConfig has an enum, an int, and a duration field.
//
// The format package parses the prompted answers of these kinds. The embedded
// config provides the service config methods and is not prompted for.
type answerConfig struct {
	mockConfig

	// Level is an enum field, answered by name.
	Level int `default:"None" key:"level"`
	// Count is an int field, read in base 16 after a 0x or # prefix.
	Count int `default:"1" key:"count"`
	// Timeout is a duration field.
	Timeout time.Duration `default:"10s" key:"timeout"`
}

// ruleConfig has a required field and two optional fields. One optional field
// has a default and the other has none.
//
// The embedded config provides the service config methods and is not prompted
// for. The fields are asked for by name, so Mode comes first.
type ruleConfig struct {
	mockConfig

	// Mode is optional with a default.
	Mode string `default:"auto" key:"mode"`
	// Name is required, since it has neither a default nor an optional tag.
	Name string `key:"name"`
	// Note is optional without a default.
	Note string `key:"note" optional:""`
}

// propConfig has fields that props name in different ways.
//
// The embedded config provides the service config methods and is not prompted
// for. Every field is optional, so a generation without input succeeds.
type propConfig struct {
	mockConfig

	// ThreadID has a key that differs from its lowercased name.
	ThreadID string `key:"thread_id" optional:""`
	// Avatar has a key and an alias.
	Avatar string `key:"avatar,avatarurl" optional:""`
	// SkipTLSVerify has a key and a deprecated key.
	SkipTLSVerify bool `default:"No" deprecatedkeys:"insecureskipverify" key:"skiptlsverify"`
	// Token has no key, as a field read from a URL part has none.
	Token string `optional:"" url:"user"`
	// Note has no key, and its lowercased name is the key of Remark.
	Note string `optional:"" url:"path"`
	// Remark has a key that is the lowercased name of Note.
	Remark string `key:"note" optional:""`
}

// webhookConfig is set up from a webhook URL besides its fields.
//
// The embedded config provides the service config methods and is not prompted
// for.
type webhookConfig struct {
	mockConfig

	// webhookURL is the URL that SetWebhookURL set.
	webhookURL string
	// Zone is an optional field whose name sorts after WebhookURL.
	Zone string `default:"none" key:"zone"`
}

// configService is a test service whose Config is a config of type C.
//
// The embedded service provides the service methods.
type configService[C any] struct {
	mockServiceConfig

	// Config is the config the generator fills.
	Config *C
}

// generateTimeout bounds each generation in these tests, so a generator that
// loops fails the test instead of hanging until the test binary times out.
const generateTimeout = 5 * time.Second

// errReadFailed is the error a failing input reader returns.
var errReadFailed = errors.New("read failed")

// errWebhookRejected is the error of a webhook URL that a webhookConfig rejects.
var errWebhookRejected = errors.New("webhook rejected")

func (m *mockConfig) Enums() map[string]types.EnumFormatter {
	return nil
}

// Enums returns the formatter of the Level field, whose values are None, Low,
// and High.
func (a *answerConfig) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"Level": format.CreateEnumFormatter([]string{"None", "Low", "High"}),
	}
}

// ConfigQueryResolver methods.
func (m *mockConfig) Get(key string) (string, error) {
	switch strings.ToLower(key) {
	case "host":
		return m.Host, nil
	case "port":
		return strconv.Itoa(m.Port), nil
	default:
		return "", fmt.Errorf("unknown key: %s", key)
	}
}

func (m *mockConfig) GetPropValue() (string, error) {
	// Minimal implementation for testing
	return fmt.Sprintf("%s:%d", m.Host, m.Port), nil
}

func (m *mockConfig) GetURL() *url.URL {
	if m.url == nil {
		u, _ := url.Parse("mock://url")
		m.url = u
	}

	return m.url
}

func (m *mockConfig) QueryFields() []string {
	return []string{"host", "port"}
}

func (m *mockConfig) Set(key, value string) error {
	switch strings.ToLower(key) {
	case "host":
		m.Host = value

		return nil
	case "port":
		port, err := strconv.Atoi(value)
		if err != nil {
			return err
		}

		m.Port = port

		return nil
	default:
		return fmt.Errorf("unknown key: %s", key)
	}
}

// ConfigProp methods.
func (m *mockConfig) SetFromProp(propValue string) error {
	// Minimal implementation for testing; typically parses propValue
	parts := strings.SplitN(propValue, ":", 2)
	if len(parts) == 2 {
		m.Host = parts[0]

		port, err := strconv.Atoi(parts[1])
		if err != nil {
			return err
		}

		m.Port = port
	}

	return nil
}

func (m *mockConfig) SetLogger(_ types.StdLogger) {
	// Minimal implementation, no-op
}

func (m *mockConfig) SetTemplateFile(_, _ string) error {
	return nil
}

func (m *mockConfig) SetTemplateString(_, _ string) error {
	return nil
}

func (m *mockConfig) SetURL(u *url.URL) error {
	m.url = u

	return nil
}

// SetWebhookURL sets the webhook URL, and the zone as a URL that names it does.
//
// Parameters:
//   - webhookURL: the URL, rejected when it is "invalid".
//
// Returns:
//   - error: errWebhookRejected for a rejected URL.
func (c *webhookConfig) SetWebhookURL(webhookURL string) error {
	if webhookURL == "invalid" {
		return errWebhookRejected
	}

	c.webhookURL = webhookURL
	c.Zone = "from the webhook URL"

	return nil
}

// WebhookURL returns the URL that SetWebhookURL set, as a path.
//
// Returns:
//   - *url.URL: the URL.
func (c *webhookConfig) WebhookURL() *url.URL {
	return &url.URL{Path: c.webhookURL}
}

func (m *mockServiceConfig) GetID() string {
	return "mockID"
}

func (m *mockServiceConfig) GetTemplate(_ string) (*template.Template, bool) {
	return nil, false
}

func (m *mockServiceConfig) Initialize(_ *url.URL, _ types.StdLogger) error {
	return nil
}

func (m *mockServiceConfig) Send(_ string, _ *types.Params) error {
	return nil
}

func (m *mockServiceConfig) SetLogger(_ types.StdLogger) {}

func (m *mockServiceConfig) SetTemplateFile(_, _ string) error {
	return nil
}

func (m *mockServiceConfig) SetTemplateString(_, _ string) error {
	return nil
}

func (m *mockServiceNilConfig) GetID() string {
	return "mockNilConfig"
}

func (m *mockServiceNilConfig) GetTemplate(_ string) (*template.Template, bool) {
	return nil, false
}

func (m *mockServiceNilConfig) Initialize(_ *url.URL, _ types.StdLogger) error {
	return nil
}

func (m *mockServiceNilConfig) Send(_ string, _ *types.Params) error {
	return nil
}

func (m *mockServiceNilConfig) SetLogger(_ types.StdLogger) {}

func (m *mockServiceNilConfig) SetTemplateFile(_, _ string) error {
	return nil
}

func (m *mockServiceNilConfig) SetTemplateString(_, _ string) error {
	return nil
}

func (m *mockServiceWithoutConfig) GetID() string {
	return "mockNoConfig"
}

func (m *mockServiceWithoutConfig) GetTemplate(_ string) (*template.Template, bool) {
	return nil, false
}

func (m *mockServiceWithoutConfig) Initialize(_ *url.URL, _ types.StdLogger) error {
	return nil
}

func (m *mockServiceWithoutConfig) Send(_ string, _ *types.Params) error {
	return nil
}

func (m *mockServiceWithoutConfig) SetLogger(_ types.StdLogger) {}

func (m *mockServiceWithoutConfig) SetTemplateFile(_, _ string) error {
	return nil
}

func (m *mockServiceWithoutConfig) SetTemplateString(_, _ string) error {
	return nil
}

func TestGenerator_Generate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		props   map[string]string
		input   string
		want    types.ServiceConfig
		wantErr bool
	}{
		{
			name:  "successful generation with defaults",
			props: map[string]string{},
			input: "\n8080\n",
			want: &mockConfig{
				Host: "localhost",
				Port: 8080,
			},
			wantErr: false,
		},
		{
			name:  "successful generation with props",
			props: map[string]string{"host": "example.com", "port": "9090"},
			input: "",
			want: &mockConfig{
				Host: "example.com",
				Port: 9090,
			},
			wantErr: false,
		},
		{
			name:    "error_on_invalid_port",
			props:   map[string]string{},
			input:   "\ninvalid\n",
			want:    nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Set up pipe for stdin simulation
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			// Use dependency injection instead of global os.Stdin manipulation
			g := &Generator{Input: r, Output: io.Discard}

			defer func() {
				_ = w.Close()
				_ = r.Close()
			}()

			// Write input to the pipe
			_, err = w.WriteString(tt.input)
			if err != nil {
				t.Fatal(err)
			}

			_ = w.Close()

			service := newMockServiceConfig()

			got, err := g.Generate(service, tt.props, nil)
			if (err != nil) != tt.wantErr {
				t.Errorf("Generate() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Generate() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestGenerator_GenerateParsesAnswers verifies that a prompted answer is read
// as the field's URL value would be.
//
// An enum takes its name, and an int takes a 0x or # prefix in base 16. A
// rejected answer prompts again, and when the input then ends, the generation
// fails.
func TestGenerator_GenerateParsesAnswers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name describes the case.
		name string
		// input holds the answers in prompt order, which sorts the fields by
		// name, so Count comes before Level and Timeout.
		input string
		// want is the generated config, unless wantErr is set.
		want answerConfig
		// wantErr is the error the generation fails with, or nil.
		wantErr error
	}{
		{
			name:  "enum name",
			input: "\nHigh\n\n",
			want:  answerConfig{Level: 2, Count: 1, Timeout: 10 * time.Second},
		},
		{
			name:  "enum name in any case",
			input: "\nlow\n\n",
			want:  answerConfig{Level: 1, Count: 1, Timeout: 10 * time.Second},
		},
		{
			name:  "hex int",
			input: "0x1f\n\n\n",
			want:  answerConfig{Level: 0, Count: 31, Timeout: 10 * time.Second},
		},
		{
			name:  "hash hex int",
			input: "#ff\n\n\n",
			want:  answerConfig{Level: 0, Count: 255, Timeout: 10 * time.Second},
		},
		{
			name:  "duration",
			input: "\n\n45s\n",
			want:  answerConfig{Level: 0, Count: 1, Timeout: 45 * time.Second},
		},
		{
			name:  "invalid enum name prompts again",
			input: "\nHighest\nHigh\n\n",
			want:  answerConfig{Level: 2, Count: 1, Timeout: 10 * time.Second},
		},
		{
			name:  "invalid int prompts again",
			input: "many\n7\n\n\n",
			want:  answerConfig{Level: 0, Count: 7, Timeout: 10 * time.Second},
		},
		{
			name:  "duration without a unit prompts again",
			input: "\n\n30\n30s\n",
			want:  answerConfig{Level: 0, Count: 1, Timeout: 30 * time.Second},
		},
		{
			name:    "input ends after an invalid duration",
			input:   "\n\n30\n",
			wantErr: prompt.ErrInputClosed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &configService[answerConfig]{Config: &answerConfig{}}
			g := &Generator{Input: strings.NewReader(tt.input), Output: io.Discard}

			got, err := g.Generate(service, map[string]string{}, nil)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			require.Same(t, service.Config, got)
			assert.Equal(t, tt.want.Level, service.Config.Level)
			assert.Equal(t, tt.want.Count, service.Config.Count)
			assert.Equal(t, tt.want.Timeout, service.Config.Timeout)
		})
	}
}

// TestGenerator_GenerateAnswerRules verifies how answers, props, and the end
// of the input fill each field, and that the questions and messages go to the
// generator's output.
func TestGenerator_GenerateAnswerRules(t *testing.T) {
	t.Parallel()

	// tests lists the input and props with the config or errors they give.
	tests := []struct {
		input    io.Reader
		props    map[string]string
		name     string
		wantOut  string
		wantErr  string
		want     ruleConfig
		wantErrs []error
	}{
		{
			name:    "empty answer to a required field is asked again",
			input:   strings.NewReader("\n\nalice\n\n"),
			want:    ruleConfig{Mode: "auto", Name: "alice"},
			wantOut: "field is required and has no default value",
		},
		{
			name:     "input ends at a required field",
			input:    strings.NewReader("\n"),
			wantErrs: []error{ErrRequiredFieldMissing, prompt.ErrInputClosed},
		},
		{
			name:     "input ends after an empty answer to a required field",
			input:    strings.NewReader("\n\n"),
			wantErr:  "Name: ",
			wantErrs: []error{ErrRequiredFieldMissing, prompt.ErrInputClosed},
		},
		{
			name:  "input ends at an optional field",
			input: strings.NewReader("\nalice\n"),
			want:  ruleConfig{Mode: "auto", Name: "alice"},
		},
		{
			name:    "empty prop answers an optional field",
			input:   strings.NewReader("alice\n\n"),
			props:   map[string]string{"mode": ""},
			want:    ruleConfig{Mode: "auto", Name: "alice"},
			wantOut: "Using prop value",
		},
		{
			name:  "prop answers after the input ends",
			input: strings.NewReader(""),
			props: map[string]string{"name": "alice"},
			want:  ruleConfig{Mode: "auto", Name: "alice"},
		},
		{
			name:     "read error fails an optional field",
			input:    iotest.ErrReader(errReadFailed),
			wantErr:  "Mode: ",
			wantErrs: []error{errReadFailed},
		},
		{
			name:    "questions go to the output",
			input:   strings.NewReader("\nalice\n\n"),
			want:    ruleConfig{Mode: "auto", Name: "alice"},
			wantOut: "Mode[auto]: Name: Note: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			service := &configService[ruleConfig]{Config: &ruleConfig{}}
			err := generateWithTimeout(t, &Generator{Input: tt.input, Output: &out}, service, tt.props)
			assert.Contains(t, out.String(), tt.wantOut)

			if tt.wantErrs != nil {
				for _, target := range tt.wantErrs {
					require.ErrorIs(t, err, target)
				}

				if tt.wantErr != "" {
					require.ErrorContains(t, err, tt.wantErr)
				}

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want.Mode, service.Config.Mode)
			assert.Equal(t, tt.want.Name, service.Config.Name)
			assert.Equal(t, tt.want.Note, service.Config.Note)
		})
	}
}

// TestGenerator_GenerateRejectedProp verifies that a prop that does not parse
// is reported and its field is asked for, and that input ending then fails the
// generation.
func TestGenerator_GenerateRejectedProp(t *testing.T) {
	t.Parallel()

	// tests lists the input after the rejected prop, with the count it gives or
	// the error the generation fails with.
	tests := []struct {
		wantErr   error
		name      string
		input     string
		wantCount int
	}{
		{name: "answer", input: "7\n\n\n", wantCount: 7},
		{name: "input ends", input: "", wantErr: prompt.ErrInputClosed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			service := &configService[answerConfig]{Config: &answerConfig{}}
			g := &Generator{Input: strings.NewReader(tt.input), Output: &out}

			err := generateWithTimeout(t, g, service, map[string]string{"count": "many"})
			assert.Contains(t, out.String(), "is not valid for")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantCount, service.Config.Count)
		})
	}
}

// TestGenerator_GenerateRejectsArgs verifies that the generator, which reads
// no arguments, rejects one with types.ErrInvalidArgs before it asks anything.
func TestGenerator_GenerateRejectsArgs(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	service := &configService[answerConfig]{Config: &answerConfig{}}
	g := &Generator{Input: strings.NewReader(""), Output: &out}

	_, err := g.Generate(service, nil, []string{"extra"})
	require.ErrorIs(t, err, types.ErrInvalidArgs)
	assert.Empty(t, out.String(), "nothing is asked before the arguments are checked")
}

// TestGenerator_GenerateSkipsDeprecated verifies that the generator asks only
// for the field that replaces a deprecated one.
func TestGenerator_GenerateSkipsDeprecated(t *testing.T) {
	t.Parallel()

	service := &configService[deprecatedFieldConfig]{Config: &deprecatedFieldConfig{}}
	g := &Generator{Input: strings.NewReader("example\n"), Output: io.Discard}

	_, err := g.Generate(service, map[string]string{}, nil)
	require.NoError(t, err)
	assert.Equal(t, "example", service.Config.Name)
	assert.Empty(t, service.Config.OldName)
}

// TestQuestionPrompt verifies that a question names the setting and its default.
func TestQuestionPrompt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		want     string
		question question
	}{
		{
			name:     "setting with default",
			question: question{name: "Host", defaultValue: "localhost"},
			want:     "Host[localhost]:",
		},
		{
			name:     "setting without default",
			question: question{name: "Port"},
			want:     "Port:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.question.prompt())
		})
	}
}

// newMockServiceConfig creates a new mockServiceConfig with an initialized Config.
func newMockServiceConfig() *mockServiceConfig {
	return &mockServiceConfig{
		Config: &mockConfig{},
	}
}

// TestGenerator_NilConfigInitialization verifies that a service built without a
// config, as NewService builds it, gets a filled zero config back.
//
// The service does not keep the generated config.
func TestGenerator_NilConfigInitialization(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		service types.Service
		props   map[string]string
		input   string
		want    *mockConfig
		wantErr bool
	}{
		{
			name:    "nil config gets initialized with defaults",
			service: &mockServiceNilConfig{Config: nil},
			props:   map[string]string{},
			input:   "\n8080\n",
			want: &mockConfig{
				Host: "localhost",
				Port: 8080,
			},
			wantErr: false,
		},
		{
			name:    "nil config gets initialized with provided props",
			service: &mockServiceNilConfig{Config: nil},
			props:   map[string]string{"host": "example.com", "port": "9090"},
			input:   "",
			want: &mockConfig{
				Host: "example.com",
				Port: 9090,
			},
			wantErr: false,
		},
		{
			name:    "nil config error on invalid input",
			service: &mockServiceNilConfig{Config: nil},
			props:   map[string]string{},
			input:   "\ninvalid\n",
			want:    nil,
			wantErr: true,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Set up pipe for stdin simulation
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			g := &Generator{Input: r, Output: io.Discard}

			defer func() {
				_ = w.Close()
				_ = r.Close()
			}()

			// Write input to the pipe
			_, err = w.WriteString(tt.input)
			if err != nil {
				t.Fatal(err)
			}

			_ = w.Close()

			got, err := g.Generate(tt.service, tt.props, nil)
			if (err != nil) != tt.wantErr {
				t.Errorf("Generate() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !tt.wantErr {
				gotConfig, ok := got.(*mockConfig)
				if !ok {
					t.Errorf("Generate() returned type %T, want *mockConfig", got)

					return
				}

				// Verify the config was initialized (not nil)
				if gotConfig == nil {
					t.Error("Generate() returned nil config, expected initialized config")

					return
				}

				if gotConfig.Host != tt.want.Host {
					t.Errorf("Generate() host = %v, want %v", gotConfig.Host, tt.want.Host)
				}

				if gotConfig.Port != tt.want.Port {
					t.Errorf("Generate() port = %v, want %v", gotConfig.Port, tt.want.Port)
				}

				// The generated config is returned, and the service does not keep it.
				if mockSvc, ok := tt.service.(*mockServiceNilConfig); ok && mockSvc.Config != nil {
					t.Error("Generate() stored a config in service.Config, want it left nil")
				}
			}
		})
	}
}

// TestGenerator_FillsExistingConfig verifies that a service with a config gets
// that config filled in and returned, rather than a new one.
func TestGenerator_FillsExistingConfig(t *testing.T) {
	t.Parallel()

	service := newMockServiceConfig()
	g := &Generator{Input: strings.NewReader(""), Output: io.Discard}

	got, err := g.Generate(service, map[string]string{"host": "example.com", "port": "9090"}, nil)
	require.NoError(t, err)

	assert.Same(t, service.Config, got)
	assert.Equal(t, "example.com", service.Config.Host)
	assert.Equal(t, 9090, service.Config.Port)
}

// TestGenerator_DefaultsAndPropsOverrideExistingConfig tests that provided props
// override the default values in an existing config.
func TestGenerator_DefaultsAndPropsOverrideExistingConfig(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		service *mockServiceConfig
		props   map[string]string
		input   string
		want    *mockConfig
		wantErr bool
	}{
		{
			name:    "props override defaults",
			service: &mockServiceConfig{Config: &mockConfig{Host: "existing.com", Port: 3000}},
			props:   map[string]string{"port": "9000"},
			input:   "",
			want: &mockConfig{
				Host: "localhost", // defaults are used when not in props
				Port: 9000,
			},
			wantErr: false,
		},
		{
			name:    "user input overrides defaults",
			service: &mockServiceConfig{Config: &mockConfig{Host: "original.com", Port: 4000}},
			props:   map[string]string{},
			input:   "\n5000\n",
			want: &mockConfig{
				Host: "localhost", // defaults are used when not in props
				Port: 5000,
			},
			wantErr: false,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Set up pipe for stdin simulation
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			g := &Generator{Input: r, Output: io.Discard}

			defer func() {
				_ = w.Close()
				_ = r.Close()
			}()

			// Write input to the pipe
			_, err = w.WriteString(tt.input)
			if err != nil {
				t.Fatal(err)
			}

			_ = w.Close()

			got, err := g.Generate(tt.service, tt.props, nil)
			if (err != nil) != tt.wantErr {
				t.Errorf("Generate() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !tt.wantErr {
				gotConfig, ok := got.(*mockConfig)
				if !ok {
					t.Errorf("Generate() returned type %T, want *mockConfig", got)

					return
				}

				if gotConfig.Host != tt.want.Host {
					t.Errorf("Generate() host = %v, want %v", gotConfig.Host, tt.want.Host)
				}

				if gotConfig.Port != tt.want.Port {
					t.Errorf("Generate() port = %v, want %v", gotConfig.Port, tt.want.Port)
				}
			}
		})
	}
}

// TestGenerator_ServiceWithoutConfigField tests that services without a Config field
// return ErrInvalidConfigField.
func TestGenerator_ServiceWithoutConfigField(t *testing.T) {
	t.Parallel()

	// Set up pipe for stdin simulation
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	g := &Generator{Input: r, Output: io.Discard}

	defer func() {
		_ = w.Close()
		_ = r.Close()
	}()

	// Write empty input to the pipe
	_, err = w.WriteString("")
	if err != nil {
		t.Fatal(err)
	}

	_ = w.Close()

	// Service without Config field should return ErrInvalidConfigField
	_, err = g.Generate(&mockServiceWithoutConfig{}, map[string]string{}, nil)
	if err == nil {
		t.Error("Generate() expected error for service without Config field")

		return
	}

	if !errors.Is(err, ErrInvalidConfigField) {
		t.Errorf("Generate() error = %v, want ErrInvalidConfigField", err)
	}
}

// TestGenerator_GeneratePropKeys verifies which field each prop answers.
//
// A rejected prop fails the generation before any question is asked.
func TestGenerator_GeneratePropKeys(t *testing.T) {
	t.Parallel()

	// tests lists the props with the config, output, or errors they give.
	tests := []struct {
		props   map[string]string
		wantErr error
		name    string
		wantOut string
		want    propConfig
	}{
		{
			name:    "key that differs from the field name",
			props:   map[string]string{"thread_id": "123"},
			want:    propConfig{ThreadID: "123"},
			wantOut: "Using prop value 123 for thread_id",
		},
		{
			name:  "alias",
			props: map[string]string{"avatarurl": "https://example.com/a.png"},
			want:  propConfig{Avatar: "https://example.com/a.png"},
		},
		{
			name:  "deprecated key",
			props: map[string]string{"insecureskipverify": "yes"},
			want:  propConfig{SkipTLSVerify: true},
		},
		{
			name:    "key in another case",
			props:   map[string]string{"THREAD_ID": "123"},
			want:    propConfig{ThreadID: "123"},
			wantOut: "Using prop value 123 for THREAD_ID",
		},
		{
			name:  "lowercased field name",
			props: map[string]string{"threadid": "123"},
			want:  propConfig{ThreadID: "123"},
		},
		{
			name:  "field without a key",
			props: map[string]string{"Token": "secret"},
			want:  propConfig{Token: "secret"},
		},
		{
			name:  "key that is another field's name",
			props: map[string]string{"note": "hello"},
			want:  propConfig{Remark: "hello"},
		},
		{
			name:    "prop that names no field",
			props:   map[string]string{"bogus": "1"},
			wantErr: format.ErrInvalidConfigKey,
		},
		{
			name:    "field name with a look-alike letter",
			props:   map[string]string{"ſkiptlsverify": "yes"},
			wantErr: format.ErrInvalidConfigKey,
		},
		{
			name:    "key and alias of one field",
			props:   map[string]string{"avatar": "a", "avatarurl": "b"},
			wantErr: format.ErrConflictingKeys,
		},
		{
			name:    "key and field name of one field",
			props:   map[string]string{"thread_id": "1", "threadid": "2"},
			wantErr: format.ErrConflictingKeys,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			service := &configService[propConfig]{Config: &propConfig{}}
			g := &Generator{Input: strings.NewReader(""), Output: &out}

			err := generateWithTimeout(t, g, service, tt.props)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorIs(t, err, types.ErrInvalidProp)

				for key := range tt.props {
					require.ErrorContains(t, err, key)
				}

				assert.Empty(t, out.String(), "no question may be asked")

				return
			}

			require.NoError(t, err)
			assert.Contains(t, out.String(), tt.wantOut)
			assert.Equal(t, tt.want.ThreadID, service.Config.ThreadID)
			assert.Equal(t, tt.want.Avatar, service.Config.Avatar)
			assert.Equal(t, tt.want.SkipTLSVerify, service.Config.SkipTLSVerify)
			assert.Equal(t, tt.want.Token, service.Config.Token)
			assert.Equal(t, tt.want.Note, service.Config.Note)
			assert.Equal(t, tt.want.Remark, service.Config.Remark)
		})
	}
}

// TestGenerator_GenerateWebhookURL verifies that a config that is set up from a
// webhook URL is asked for it last, or takes it from a prop in any case. A
// generation without one fails.
func TestGenerator_GenerateWebhookURL(t *testing.T) {
	t.Parallel()

	// tests lists the input and the props with the webhook URL or the error they
	// give.
	tests := []struct {
		props   map[string]string
		wantErr error
		name    string
		input   string
		want    string
	}{
		{name: "answer", input: "a zone\nhttps://example.com\n", want: "https://example.com"},
		{name: "rejected answer", input: "a zone\ninvalid\n\nhttps://example.com\n", want: "https://example.com"},
		{name: "prop", props: map[string]string{"webhookurl": "https://example.com"}, want: "https://example.com"},
		{name: "prop in the setting's case", props: map[string]string{"WebhookURL": "https://example.com"}, want: "https://example.com"},
		{name: "no answer", wantErr: ErrRequiredFieldMissing},
		{name: "rejected prop", props: map[string]string{"webhookurl": "invalid"}, wantErr: errWebhookRejected},
		{
			name:    "two props",
			props:   map[string]string{"webhookurl": "a", "WebhookURL": "b"},
			wantErr: format.ErrConflictingKeys,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &configService[webhookConfig]{Config: &webhookConfig{}}
			g := &Generator{Input: strings.NewReader(tt.input), Output: io.Discard}

			err := generateWithTimeout(t, g, service, tt.props)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorContains(t, err, "WebhookURL")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, service.Config.webhookURL)
			assert.Equal(t, "from the webhook URL", service.Config.Zone, "the webhook URL is set last")
		})
	}

	t.Run("prop for a config without a webhook", func(t *testing.T) {
		t.Parallel()

		service := &configService[propConfig]{Config: &propConfig{}}
		g := &Generator{Input: strings.NewReader(""), Output: io.Discard}

		err := generateWithTimeout(t, g, service, map[string]string{"webhookurl": "https://example.com"})
		require.ErrorIs(t, err, format.ErrInvalidConfigKey)
	})
}

// generateWithTimeout runs Generate and fails the test when it does not return
// within the generation timeout, so a generator that keeps asking after its
// input ends fails instead of hanging.
//
// Parameters:
//   - t: the test.
//   - g: the generator.
//   - service: the service to generate a config for.
//   - props: the props.
//
// Returns:
//   - error: the error Generate returned.
func generateWithTimeout(t *testing.T, g *Generator, service types.Service, props map[string]string) error {
	t.Helper()

	done := make(chan error, 1)

	go func() {
		_, err := g.Generate(service, props, nil)
		done <- err
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(generateTimeout):
		t.Fatal("Generate did not return after the input ended")

		return nil
	}
}
