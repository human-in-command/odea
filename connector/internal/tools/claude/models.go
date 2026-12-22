// Claude Code's model catalog, declared by the connector (`modeles` field of the
// installation) and served when a spawn is re-checked. Dynamic —
// `GET /v1/models` answers 200 with the subscription's OAuth token (measured: 13
// models, the anthropic-version header required) — in-memory cache of about 1 h,
// the last success survives an outage, otherwise a static fallback. The tool's
// section in the machine configuration can replace everything ("modeles", the
// static fallback the user wanted, in case all else fails).
//
// Each entry carries its context window — `max_input_tokens` from the same API on
// the account side, the measured value in the static fallback; absent or
// unreadable: 0, the field is not sent.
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

// AnthropicModelsURL: the account's models, with the subscription token.
const AnthropicModelsURL = "https://api.anthropic.com/v1/models"

// Cache rates: a fresh read is good for one hour; a failure is not repeated
// before five minutes (the last success — or the static fallback — serves in the
// meantime).
const (
	modelsFreshness = time.Hour
	modelsRetry     = 5 * time.Minute
)

// staticModels: the minimal safe pre-fetch fallback used before the connector
// fetches GET /api/v3/connector/catalog (or against a legacy server).
var staticModels = []contract.CatalogModel{
	{ID: "claude-sonnet-4-6", Window: 1000000},
}

var _ contract.CatalogConsumer = (*Claude)(nil)

// WireCatalog implements contract.CatalogConsumer.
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

// CatalogModels: contract.ModelCatalog. The machine configuration first,
// then the account, the catalog fallback last; the default is only marked when
// the tool's settings say so.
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
	// fresh: nobody re-reads; not fresh and the last attempt is old: the API is
	// retried (a successful read is good for one hour, a failure gives five minutes
	// of peace) — the declaration and the re-check share the same cache.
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

// setModelsAttempt: keeps the list (the success) and the time of the attempt.
func (c *Claude) setModelsAttempt(l []contract.CatalogModel) {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	if len(l) > 0 {
		c.modelsRead = l
	}
	c.modelsTriedAt = time.Now()
}

// AnthropicModels: the list of the account's models — the subscription's OAuth
// token (~/.claude/.credentials.json), re-read on each read, in memory only,
// never logged.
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

// ModelsAgent: the HTTP agent of the model read (that of the quotas lives in
// internal/providers, which this package cannot import).
const ModelsAgent = "odea-connector/1"

// responseModels: `{"data": [{"id": …, "max_input_tokens": …}, …]}` — the
// readable identifiers, in the service's order, MaxModels at most; the window of
// each (`max_input_tokens`, absent or unreadable: 0, the field is not sent).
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

// withSettingsDefault: marks the default the TOOL gave itself
// (~/.claude/settings.json, "model" key) when it is in the catalog — never a
// guessed default: absent from the settings, no entry is marked (the empty choice
// stays "the tool's default"). Returns a copy: the cache is not touched.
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

// settingsModel: the default model set in Claude Code's settings, "" if
// absent or unreadable.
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
