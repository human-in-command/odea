package ui

import (
	"encoding/json"
	"errors"

	"odea/server/internal/domain"
)

var errAPIKeyNotText = errors.New("api_key must be a text")

// apiKeyField keeps a key masked from the moment the body is read (#3296): neither the
// body printed whole nor a decoding error shows it.
type apiKeyField struct {
	key     domain.APIKey
	refusal *domain.Refusal
}

func (*apiKeyField) OpenAPIRequestType() string { return "string" }

func (field *apiKeyField) UnmarshalJSON(data []byte) error {
	var raw string
	if json.Unmarshal(data, &raw) != nil {
		return errAPIKeyNotText
	}
	field.key, field.refusal = domain.NewAPIKey(raw)
	return nil
}

func (field *apiKeyField) read() (domain.APIKey, error) {
	if field.refusal != nil {
		return domain.APIKey{}, field.refusal
	}
	if field.key.Reveal() == "" {
		_, missing := domain.NewAPIKey("")
		return domain.APIKey{}, missing
	}
	return field.key, nil
}
