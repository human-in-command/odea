package domain

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"odea/shared/apiv3"
)

const (
	maxAPIKeyBytes  = 4096
	minAPIKeyBytes  = 8
	redactedAPIKey  = "[redacted]"
	apiKeyFieldName = "api_key"
)

type APIKey struct{ reveal func() string }

func NewAPIKey(raw string) (APIKey, *Refusal) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return APIKey{}, invalidAPIKey("The API key is empty.", "must not be empty")
	}
	if len(value) < minAPIKeyBytes || len(value) > maxAPIKeyBytes {
		return APIKey{}, invalidAPIKey(
			fmt.Sprintf("An API key holds %d to %d characters.", minAPIKeyBytes, maxAPIKeyBytes), "unexpected length")
	}
	for i := range len(value) {
		if value[i] <= ' ' || value[i] > '~' {
			return APIKey{}, invalidAPIKey("The API key holds a space or a character no key uses.", "unexpected character")
		}
	}
	return APIKey{reveal: func() string { return value }}, nil
}

func invalidAPIKey(why, problem string) *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, why, "Copy the key again from the provider's page.",
		apiv3.FieldProblem{Name: apiKeyFieldName, Problem: problem})
}

func (key APIKey) Reveal() string {
	if key.reveal == nil {
		return ""
	}
	return key.reveal()
}

func (APIKey) String() string                 { return redactedAPIKey }
func (APIKey) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redactedAPIKey) }
func (APIKey) MarshalJSON() ([]byte, error)   { return json.Marshal(redactedAPIKey) }
func (APIKey) LogValue() slog.Value           { return slog.StringValue(redactedAPIKey) }
