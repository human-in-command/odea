package vibe

// The model catalog of Mistral Vibe (`vibe`).
//
// Resolution order:
//   1. The machine configuration (`outils.vibe.modeles`), when set;
//   2. The user's Vibe configuration (`$VIBE_HOME/config.toml`, defaulting to
//      `~/.vibe/config.toml`): `[[models]]` entries whose provider is `mistral`
//      (local `llamacpp` entries are omitted unless explicitly configured in
//      Odea), with `active_model` marked as default;
//   3. Built-in defaults (`knownWindows`: Mistral Large 4, Mistral 5 Flash and
//      Nano with 1M context, Mistral Medium 3.5 with 256k), only when the
//      installed Vibe is known to ship them (`builtinModelsMinVersion`).
//      Otherwise nothing is named and Vibe keeps its own default model.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/toolcompat"
)

// builtinModelsMinVersion: the first Vibe version measured to know the built-in
// Mistral models without a `[[models]]` block of the user (Vibe 3.1.5 schema).
// An older or unreadable version is never offered the built-in list: Vibe would
// not find the model in its own `config.toml` and the launch would fail.
const builtinModelsMinVersion = "3.1.5"

// builtinModelsKnown (pure): whether this Vibe version knows the built-in list.
func builtinModelsKnown(version string) bool {
	have, err := toolcompat.ParseVersion(version)
	if err != nil {
		return false
	}
	min, err := toolcompat.ParseVersion(builtinModelsMinVersion)
	if err != nil {
		return false
	}
	return toolcompat.Compare(have, min) >= 0
}

const (
	defaultModelID = "mistral-large-4-0"
	// mistralWindow1M: minimal safe pre-fetch fallback window for Mistral Large 4.
	mistralWindow1M = 1_048_576
	// mistralWindow256K: minimal safe pre-fetch fallback window for other models.
	mistralWindow256K = 262_144
)

var _ contract.CatalogConsumer = (*Agent)(nil)

// WireCatalog implements contract.CatalogConsumer.
func (a *Agent) WireCatalog(r contract.CatalogReader) {
	a.mu.Lock()
	a.catalog = r
	a.mu.Unlock()
}

func (a *Agent) catalogSnapshot() contract.CatalogReader {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.catalog
}

// modelRe: a valid Vibe model alias or identifier (no leading dash, no spaces).
var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,99}$`)

// ModelAllowed (pure): nil if the model alias/identifier is safe to pass to Vibe.
func ModelAllowed(model string) error {
	if !modelRe.MatchString(model) || len(model) > 100 {
		return fmt.Errorf("unreadable model %q for vibe", model)
	}
	return nil
}

// DefaultModels (pure): minimal safe pre-fetch Mistral model when no catalog,
// `config.toml`, or machine `modeles` list is present.
func DefaultModels() []contract.CatalogModel {
	return []contract.CatalogModel{
		{ID: defaultModelID, Label: "Mistral Large 4", Default: true, Window: mistralWindow1M},
	}
}

func (a *Agent) defaultModels() []contract.CatalogModel {
	if cat := a.catalogSnapshot(); cat != nil {
		if l := cat.FallbackModels(Tool); len(l) > 0 {
			return l
		}
	}
	return DefaultModels()
}

// fallbackWindowForModel (pure): minimal safe pre-fetch context window when
// neither `config.toml` nor the server catalog supplies one.
func fallbackWindowForModel(id string) int {
	low := strings.ToLower(strings.TrimSpace(id))
	if low == defaultModelID || strings.HasPrefix(low, "mistral-large-4") {
		return mistralWindow1M
	}
	return mistralWindow256K
}

func resolveModelWindow(id string, cat contract.CatalogReader) int {
	if cat != nil {
		if w := cat.ContextWindow(id); w > 0 {
			return w
		}
	}
	return fallbackWindowForModel(id)
}

type parsedTOMLModel struct {
	name             string
	provider         string
	alias            string
	displayName      string
	maxContextLength int
}

// ParseConfigModels (pure): extracts Mistral models from Vibe's `config.toml`
// (`active_model` and `[[models]]` tables). Non-Mistral providers such as
// `llamacpp` are skipped. Returns nil if no Mistral models are defined.
func ParseConfigModels(configTOML string) []contract.CatalogModel {
	return parseConfigModelsWithCatalog(configTOML, nil)
}

func parseConfigModelsWithCatalog(configTOML string, cat contract.CatalogReader) []contract.CatalogModel {
	activeModel, raw := parseTOMLModelEntries(configTOML)
	return buildParsedConfigModels(activeModel, raw, cat)
}

func parseTOMLModelEntries(configTOML string) (string, []parsedTOMLModel) {
	activeModel := ""
	inModels := false
	inTopLevel := true
	var cur *parsedTOMLModel
	var raw []parsedTOMLModel
	flush := func() {
		if cur != nil {
			raw = append(raw, *cur)
			cur = nil
		}
	}
	for _, lineRaw := range strings.Split(configTOML, "\n") {
		line := strings.TrimSpace(lineRaw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			flush()
			inTopLevel = false
			inModels = line == "[[models]]"
			if inModels {
				cur = &parsedTOMLModel{}
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if inTopLevel && key == "active_model" {
			activeModel = unquoteTOML(v)
		} else if inModels && cur != nil {
			applyTOMLModelField(cur, key, v)
		}
	}
	flush()
	return activeModel, raw
}

func applyTOMLModelField(cur *parsedTOMLModel, key, v string) {
	switch key {
	case "name":
		cur.name = unquoteTOML(v)
	case "provider":
		cur.provider = strings.ToLower(unquoteTOML(v))
	case "alias":
		cur.alias = unquoteTOML(v)
	case "display_name":
		cur.displayName = unquoteTOML(v)
	case "max_context_length", "context_window", "max_context_tokens":
		cur.maxContextLength = parseTOMLInt(v)
	}
}

func buildParsedConfigModels(activeModel string, raw []parsedTOMLModel, cat contract.CatalogReader) []contract.CatalogModel {
	var out []contract.CatalogModel
	seen := map[string]bool{}
	hasDefault := false
	for _, m := range raw {
		if m.provider != "" && m.provider != Provider {
			continue
		}
		id := m.alias
		if id == "" {
			id = m.name
		}
		if id == "" || seen[id] || ModelAllowed(id) != nil {
			continue
		}
		seen[id] = true
		win := m.maxContextLength
		if win <= 0 {
			win = resolveModelWindow(id, cat)
		}
		if win > contract.MaxModelWindow {
			win = 0
		}
		label := m.displayName
		if label == "" {
			label = id
		}
		isDef := activeModel != "" && (id == activeModel || m.name == activeModel)
		if isDef {
			hasDefault = true
		}
		out = append(out, contract.CatalogModel{
			ID:      id,
			Label:   strings.TrimSpace(contract.Truncate(strings.Join(strings.Fields(label), " "), contract.MaxModelLabel)),
			Default: isDef,
			Window:  win,
		})
		if len(out) >= contract.MaxModels {
			break
		}
	}
	if len(out) > 0 && !hasDefault {
		out[0].Default = true
	}
	return out
}

func unquoteTOML(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		q := s[0]
		if end := strings.IndexByte(s[1:], q); end >= 0 {
			return s[1 : 1+end]
		}
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func parseTOMLInt(raw string) int {
	s := unquoteTOML(raw)
	s = strings.ReplaceAll(s, "_", "")
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// CatalogModels: contract.ModelCatalog. Machine configuration first, then
// `$VIBE_HOME/config.toml`, then catalog / safe built-in defaults when this
// Vibe version knows them (else none: Vibe keeps its own default).
func (a *Agent) CatalogModels() []contract.CatalogModel {
	cat := a.catalogSnapshot()
	if l := contract.ConfModels(a.conf); l != nil {
		var kept []contract.CatalogModel
		for _, m := range l {
			if ModelAllowed(m.ID) == nil {
				if m.Window <= 0 && cat != nil {
					if w := cat.ContextWindow(m.ID); w > 0 {
						m.Window = w
					}
				}
				kept = append(kept, m)
			}
		}
		return kept
	}
	if vh := a.vibeHome(); vh != "" {
		if b, err := os.ReadFile(filepath.Join(vh, "config.toml")); err == nil {
			if l := parseConfigModelsWithCatalog(string(b), cat); len(l) > 0 {
				return l
			}
		}
	}
	bin := a.binary("")
	if bin == "" {
		return nil
	}
	if version, _ := a.cliVersionAndCaps(bin); !builtinModelsKnown(version) {
		return nil
	}
	return a.defaultModels()
}

// defaultModel: the catalog's default model ("": leave to Vibe's own default).
func (a *Agent) defaultModel() string {
	l := a.CatalogModels()
	for _, m := range l {
		if m.Default {
			return m.ID
		}
	}
	if len(l) > 0 {
		return l[0].ID
	}
	return ""
}

// windowOf: the context window for `model`, falling back to catalog / safe default.
func (a *Agent) windowOf(model string) int {
	if model != "" {
		for _, m := range a.CatalogModels() {
			if m.ID == model && m.Window > 0 {
				return m.Window
			}
		}
		return resolveModelWindow(model, a.catalogSnapshot())
	}
	return mistralWindow256K
}
