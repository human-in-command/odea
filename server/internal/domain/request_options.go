package domain

import (
	"encoding/json"
	"strings"
)

func ParseRequestOptions(raw []byte) []string {
	var parsed []string
	if err := json.Unmarshal(raw, &parsed); err == nil {
		return parsed
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	return ParseRequestOptionItems(items)
}

func ParseRequestOptionItems(items []json.RawMessage) []string {
	if len(items) == 0 {
		return nil
	}
	parsed := make([]string, 0, len(items))
	for _, item := range items {
		var text string
		if err := json.Unmarshal(item, &text); err == nil {
			parsed = append(parsed, strings.TrimSpace(text))
			continue
		}
		var obj struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(item, &obj); err == nil {
			parsed = append(parsed, strings.TrimSpace(obj.Label))
		}
	}
	return parsed
}
