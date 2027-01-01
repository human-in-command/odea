// The account's model list (`GET /v1/models`, subscription OAuth token) needs the `anthropic-version` header, else 400.
// Cached about one hour; a failed read keeps the last success, else the static fallback.
// `max_input_tokens` is 0 when absent or unreadable: the field is then not sent.
package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
)

const AnthropicModelsURL = "https://api.anthropic.com/v1/models"

const (
	modelsFreshness = time.Hour
	modelsRetry     = 5 * time.Minute
)

// Used before the connector fetches GET /api/v3/connector/catalog, and against a legacy server.
var staticModels = []contract.CatalogModel{
	{ID: "claude-sonnet-4-6", Window: 1000000},
}

var _ contract.CatalogConsumer = (*Claude)(nil)

func (c *Claude) WireCatalog(r contract.CatalogReader) {
	c.mmu.Lock()
	c.catalog = r
	c.mmu.Unlock()
}

func (c *Claude) catalogSnapshot() contract.CatalogReader {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	return c.catalog
}

func (c *Claude) fallbackModels() []contract.CatalogModel {
	if cat := c.catalogSnapshot(); cat != nil {
		if l := cat.FallbackModels(Tool); len(l) > 0 {
			return l
		}
	}
	return staticModels
}

func (c *Claude) enrichWindows(l []contract.CatalogModel) []contract.CatalogModel {
	cat := c.catalogSnapshot()
	if cat == nil || len(l) == 0 {
		return l
	}
	out := make([]contract.CatalogModel, len(l))
	copy(out, l)
	for i := range out {
		if out[i].Window <= 0 {
			if w := cat.ContextWindow(out[i].ID); w > 0 {
				out[i].Window = w
			}
		}
	}
	return out
}

func (c *Claude) CatalogModels() []contract.CatalogModel {
	if l := contract.ConfModels(c.conf); l != nil {
		return l
	}
	c.mmu.Lock()
	disabled := c.disableStoredLoginQuota
	c.mmu.Unlock()
	if disabled {
		return withSettingsDefault(c.fallbackModels(), c.root)
	}
	last, triedAt := c.modelsCache()
	if !(len(last) > 0 && time.Since(triedAt) < modelsFreshness) &&
		time.Since(triedAt) >= modelsRetry && c.readAPIModels != nil {
		if l, err := c.readAPIModels(); err == nil && len(l) > 0 {
			last = l
		}
		c.setModelsAttempt(last)
	}
	if len(last) == 0 {
		last = c.fallbackModels()
	} else {
		last = c.enrichWindows(last)
	}
	return withSettingsDefault(last, c.root)
}

func (c *Claude) modelsCache() ([]contract.CatalogModel, time.Time) {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	return c.modelsRead, c.modelsTriedAt
}

func (c *Claude) setModelsAttempt(l []contract.CatalogModel) {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	if len(l) > 0 {
		c.modelsRead = l
	}
	c.modelsTriedAt = time.Now()
}

// Reads the subscription's OAuth token from ~/.claude/.credentials.json on each read.
// The token stays in memory and is never logged.
func AnthropicModels(path string) ([]contract.CatalogModel, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, &contract.Failure{Reason: "Claude credentials missing or unreadable"}
	}
	var f struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(raw, &f) != nil || f.ClaudeAiOauth.AccessToken == "" {
		return nil, &contract.Failure{Reason: "no Claude OAuth token on this machine"}
	}
	status, body, err := api.Request("GET", AnthropicModelsURL, nil, map[string]string{
		"Authorization":     "Bearer " + f.ClaudeAiOauth.AccessToken,
		"anthropic-beta":    "oauth-2025-04-20",
		"anthropic-version": "2023-06-01", // required: without it, 400 (measured)
		"User-Agent":        ModelsAgent,
	}, 15*time.Second, nil)
	f.ClaudeAiOauth.AccessToken = "" // only lives within this call
	if err != nil {
		return nil, &contract.Failure{Reason: "Anthropic models unreachable"}
	}
	if status >= 400 {
		return nil, contract.NewFailure("Anthropic models: HTTP %d", status)
	}
	return responseModels(body)
}

// Separate from the quota reader's agent in internal/providers, which this package cannot import.
const ModelsAgent = "odea-connector/1"

// Response: a `data` list of `id` and `max_input_tokens`; a window absent or unreadable is 0.
func responseModels(raw []byte) ([]contract.CatalogModel, error) {
	var body struct {
		Data []json.RawMessage `json:"data"`
	}
	if !unmarshalObject(raw, &body) {
		return nil, &contract.Failure{Reason: "unreadable response from Anthropic models"}
	}
	var out []contract.CatalogModel
	for _, rawItem := range body.Data {
		var o struct {
			ID             json.RawMessage `json:"id"`
			MaxInputTokens json.RawMessage `json:"max_input_tokens"`
		}
		if !unmarshalObject(rawItem, &o) || !rawTruthy(o.ID) {
			continue // neither nil (str(None) would say "None"), nor empty after cleaning
		}
		id := strings.TrimSpace(rawStr(o.ID))
		if id == "" || len([]rune(id)) > 100 {
			continue
		}
		window := 0
		if n, ok := rawStrictInt(o.MaxInputTokens); ok && n >= 1 {
			window = n
		}
		if len(out) >= contract.MaxModels {
			break
		}
		out = append(out, contract.CatalogModel{ID: id, Window: window})
	}
	if len(out) == 0 {
		return nil, errors.New("no model in Anthropic response")
	}
	return out, nil
}

// Marks the default Claude Code set itself (settings.json, "model") when it is in the catalog; never a guessed one.
// Absent from the settings, no entry is marked: the empty choice stays "the tool's default".
// Returns a copy: the cache is not touched.
func withSettingsDefault(l []contract.CatalogModel, root string) []contract.CatalogModel {
	m := settingsModel(root)
	out := make([]contract.CatalogModel, len(l))
	copy(out, l)
	if m == "" {
		return out
	}
	for i := range out {
		out[i].Default = out[i].ID == m
	}
	return out
}

func settingsModel(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err != nil {
		return ""
	}
	var r struct {
		Model flexString `json:"model"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	return strings.TrimSpace(string(r.Model))
}
