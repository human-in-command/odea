package providers

// The readings of OpenCode's configuration and auth.json, by provider id.

import (
	"encoding/json"
	"strings"
)

type openCodeConfigDoc struct {
	Model    string `json:"model"`
	Provider map[string]struct {
		Options struct {
			APIKey string `json:"apiKey"`
		} `json:"options"`
		Whitelist []string `json:"whitelist"`
	} `json:"provider"`
}

// parseOpenCodeConfig: nil if unreadable; `//` lines (JSONC) are ignored.
func parseOpenCodeConfig(config string) *openCodeConfigDoc {
	var lines []string
	for _, l := range strings.Split(config, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "//") {
			lines = append(lines, l)
		}
	}
	var doc openCodeConfigDoc
	if json.Unmarshal([]byte(strings.Join(lines, "\n")), &doc) != nil {
		return nil
	}
	return &doc
}

// openCodeConfigKeyFile (pure): the `{file:<path>}` of the provider's apiKey.
func openCodeConfigKeyFile(config, provider string) string {
	doc := parseOpenCodeConfig(config)
	if doc == nil {
		return ""
	}
	m := reFileRef.FindStringSubmatch(strings.TrimSpace(doc.Provider[provider].Options.APIKey))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// openCodeConfigNames (pure): the config mentions the provider, or a default
// model of it.
func openCodeConfigNames(config, provider string) bool {
	doc := parseOpenCodeConfig(config)
	if doc == nil {
		return false
	}
	if _, ok := doc.Provider[provider]; ok {
		return true
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(doc.Model)), provider+"/")
}

// openCodeAuthHas (pure): auth.json holds an entry for the provider.
func openCodeAuthHas(raw []byte, provider string) bool {
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	entry := strings.TrimSpace(string(doc[provider]))
	return entry != "" && entry != "null"
}

// openCodeAuthKey (pure): the token of the provider's auth.json entry;
// malformed input yields none, never a secret.
func openCodeAuthKey(raw []byte, provider string) string {
	var doc map[string]struct {
		Key    string `json:"key"`
		Access string `json:"access"`
		Token  string `json:"token"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	e := doc[provider]
	for _, candidate := range []string{e.Key, e.Access, e.Token} {
		if key := cleanSecret(candidate, gatewayMaxKeyLen); key != "" {
			return key
		}
	}
	return ""
}

func cleanSecret(s string, maxLen int) string {
	k := strings.TrimSpace(s)
	if k == "" || len(k) > maxLen || strings.ContainsAny(k, " \t\r\n") {
		return ""
	}
	return k
}
