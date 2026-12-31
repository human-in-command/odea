package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAPIKeyFieldNeverShowsTheKey(t *testing.T) {
	t.Parallel()
	const sample = "test-key-0123456789"
	var body createToolAccountBody
	if err := json.Unmarshal([]byte(`{"provider":"anthropic","label":"Work","api_key":"`+sample+`"}`), &body); err != nil {
		t.Fatal(err)
	}
	if text := fmt.Sprintf("%v %+v %#v", body, body, body); strings.Contains(text, sample) {
		t.Errorf("the body shows the key: %s", text)
	}
	key, err := body.APIKey.read()
	if err != nil || key.Reveal() != sample {
		t.Fatalf("read = %v", err)
	}
	for name, raw := range map[string]string{
		"missing": `{}`, "null": `{"api_key":null}`, "spaces": `{"api_key":"test key with spaces"}`,
	} {
		var refused storeCredentialBody
		if err := json.Unmarshal([]byte(raw), &refused); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := refused.APIKey.read(); err == nil || strings.Contains(err.Error(), "with spaces") {
			t.Errorf("%s = %v, want a refusal without the key", name, err)
		}
	}
	var number storeCredentialBody
	if err := json.Unmarshal([]byte(`{"api_key":1234567890123}`), &number); err == nil || strings.Contains(err.Error(), "1234567890123") {
		t.Errorf("a number = %v", err)
	}
}
