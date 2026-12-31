package farazsms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
)

const (
	apiBaseURL   = "https://api.farazsms.com"
	simplePath   = "/ws/v1/sms/simple"
	patternPath  = "/ws/v1/sms/pattern"
	contentType  = "application/json"
	apiKeyHeader = "Api-Key"
)

type simplePayload struct {
	LineNumber   string   `json:"line_number"`
	Text         string   `json:"text"`
	Recipients   []string `json:"recipients"`
	NumberFormat string   `json:"number_format"`
}

type patternPayload struct {
	Code         string            `json:"code"`
	Attributes   map[string]string `json:"attributes"`
	Recipient    string            `json:"recipient"`
	LineNumber   string            `json:"line_number"`
	NumberFormat string            `json:"number_format"`
}

type apiReply struct {
	Status  string          `json:"status"`
	Message json.RawMessage `json:"message"`
}

func (s *Service) postJSON(ctx context.Context, config *Config, path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encoding request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating request: %w", redact.URLError(err))
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", contentType)
	req.Header.Set(apiKeyHeader, config.APIKey)

	res, err := s.client.Prefer(s.HTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("sending request to Faraz SMS API: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)
	defer func() { _ = res.Body.Close() }()

	raw, readErr := httpbody.Read(res.Body)
	reply := apiReply{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &reply)
	}

	reason := replyMessage(reply.Message)
	reason = redact.ServerText(reason, req, configredact.Secrets(config)...)

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return httpbody.RefusalError(ErrSendFailed, res.StatusCode, reason, readErr)
	}

	if strings.EqualFold(reply.Status, "error") {
		if reason == "" {
			reason = "the API reported an error"
		}

		return fmt.Errorf("%w: %s", ErrSendFailed, reason)
	}

	return nil
}

func replyMessage(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}

	return strings.TrimSpace(string(raw))
}
