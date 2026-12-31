package vibe

// Order: machine configuration, then the user's Vibe config (mistral `[[models]]` only; llamacpp only when set in Odea), then built-in defaults.
// Built-ins are offered only to a Vibe known to ship them.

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

// The first Vibe version known to ship the built-in Mistral models (Vibe 3.1.5 schema). An older or unreadable version is never offered them: the launch would fail.
const builtinModelsMinVersion = "3.1.5"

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
	defaultModelID    = "mistral-large-4-0"
	mistralWindow1M   = 1_048_576
	mistralWindow256K = 262_144
)

var _ contract.CatalogConsumer = (*Agent)(nil)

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

// No leading dash or spaces: the value is passed on as a command-line argument.
var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,99}$`)

func ModelAllowed(model string) error {
	if !modelRe.MatchString(model) || len(model) > 100 {
		return fmt.Errorf("unreadable model %q for vibe", model)
	}
	return nil
}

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

// Empty means Vibe keeps its own default model.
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
