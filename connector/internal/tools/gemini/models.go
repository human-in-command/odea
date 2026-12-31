package gemini

// `agy models` is cached for six hours at most; a failure is not retried before five minutes. The default is DefaultModel, not agy's.
// The turn's model is that of the spawn: agy sets it on each turn, and its end-of-turn JSON does not repeat it.

import (
	"os"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const (
	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\[\]-]{0,99}$`)

// invisibles: the zero-width characters the CLI leaves at the end of some labels
// (U+200B measured), and their neighbors.
var invisibles = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")

const defaultModelWindow = 1_048_576

var _ contract.CatalogConsumer = (*Agent)(nil)

func (a *Agent) WireCatalog(r contract.CatalogReader) {
	a.mmu.Lock()
	a.catalog = r
	a.mmu.Unlock()
}

func ModelWindow(id string) int {
	if strings.EqualFold(strings.TrimSpace(id), DefaultModel) {
		return defaultModelWindow
	}
	return 0
}

func resolveModelWindow(id string, cat contract.CatalogReader) int {
	if cat != nil {
		if w := cat.ContextWindow(id); w > 0 {
			return w
		}
	}
	return ModelWindow(id)
}

func isRetiredInCatalog(id string, cat contract.CatalogReader) bool {
	if cat == nil {
		return false
	}
	return cat.IsRetired(Tool, id)
}

func fallbackModels() []contract.CatalogModel {
	return []contract.CatalogModel{{ID: DefaultModel, Label: "Gemini 4 Neon (Medium)", Default: true,
		Window: defaultModelWindow}}
}

func fallbackModelsWithCatalog(cat contract.CatalogReader) []contract.CatalogModel {
	if cat != nil {
		if l := cat.FallbackModels(Tool); len(l) > 0 {
			return l
		}
	}
	return fallbackModels()
}

func outputModels(output string) []contract.CatalogModel {
	return outputModelsWithCatalog(output, nil)
}

func outputModelsWithCatalog(output string, cat contract.CatalogReader) []contract.CatalogModel {
	var out []contract.CatalogModel
	seenSet := map[string]bool{}
	for _, l := range strings.Split(reAnsi.ReplaceAllString(output, ""), "\n") {
		id, label, ok := strings.Cut(strings.TrimSpace(invisibles.Replace(l)), "\t")
		id = strings.TrimSpace(id)
		if !ok || !modelRe.MatchString(id) || seenSet[id] || isRetiredInCatalog(id, cat) {
			continue
		}
		if len(out) >= contract.MaxModels {
			break
		}
		label = strings.Join(strings.Fields(label), " ")
		seenSet[id] = true
		out = append(out, contract.CatalogModel{ID: id,
			Label:  strings.TrimSpace(contract.Truncate(label, contract.MaxModelLabel)),
			Window: resolveModelWindow(id, cat)})
	}
	fallback := -1
	for i := range out {
		if out[i].ID == DefaultModel {
			fallback = i
			break
		}
	}
	if fallback < 0 && len(out) > 0 {
		fallback = 0
	}
	if fallback >= 0 {
		out[fallback].Default = true
	}
	return out
}

func readCLIModels(bin string) (string, error) {
	cmd, end := machine.CommandWithTimeout(30*time.Second, bin, "models")
	defer end()
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func (a *Agent) CatalogModels() []contract.CatalogModel {
	if l := contract.ConfModels(a.conf); l != nil {
		return l
	}
	bin := a.binary("")
	var modTime time.Time
	if st, err := os.Stat(bin); bin != "" && err == nil {
		modTime = st.ModTime()
	}
	a.mmu.Lock()
	defer a.mmu.Unlock()
	cat := a.catalog
	changed := bin != a.binaryModels || !modTime.Equal(a.modelsModTime)
	freshEnough := len(a.modelsRead) > 0 && !changed && time.Since(a.modelsTriedAt) < modelsFreshness
	if bin != "" && !freshEnough && (changed || time.Since(a.modelsTriedAt) >= modelsRetry) && a.readModels != nil {
		output, err := a.readModels(bin)
		if l := outputModelsWithCatalog(output, cat); err == nil && len(l) > 0 {
			a.modelsRead = l
		} else {
			a.journal("models not re-read (agy models: %s, %d readable line(s))", exitCode(err), len(l))
		}
		a.binaryModels, a.modelsModTime, a.modelsTriedAt = bin, modTime, time.Now()
	}
	if len(a.modelsRead) == 0 {
		return fallbackModelsWithCatalog(cat)
	}
	out := make([]contract.CatalogModel, 0, len(a.modelsRead))
	for _, m := range a.modelsRead {
		if isRetiredInCatalog(m.ID, cat) {
			continue
		}
		if m.Window <= 0 {
			m.Window = resolveModelWindow(m.ID, cat)
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return fallbackModelsWithCatalog(cat)
	}
	return out
}

func (a *Agent) noteModel(c *conversation) {
	a.mu.Lock()
	m := c.Model
	changed := m != "" && m != c.TurnModel
	if changed {
		c.TurnModel = m
	}
	a.mu.Unlock()
	if changed {
		a.persist()
	}
}

// The model is known from the start: agy sets it on each turn; a Gemini check saw it "unknown" during the whole first turn.
func (a *Agent) ReadModel(s *contract.LocalSession) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.convs[s.Key]; c != nil {
		if c.TurnModel != "" {
			return c.TurnModel, nil
		}
		return c.Model, nil
	}
	return "", nil
}

var reEffort = regexp.MustCompile(`-(low|medium|high|xhigh|max)$`)

// Empty for an Orchestrator, whose effort cannot be set.
func ModelEffort(m string) string {
	if x := reEffort.FindStringSubmatch(m); x != nil {
		return x[1]
	}
	return ""
}

func (a *Agent) ReadReasoning(s *contract.LocalSession) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.convs[s.Key]; c != nil {
		m := c.TurnModel
		if m == "" {
			m = c.Model
		}
		return ModelEffort(m)
	}
	return ""
}

func (*Agent) ReadModelCondition(*contract.LocalSession) string { return "" }

func OutOfCreditSign(output string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, output)
}

func (a *Agent) modelGone(key string, first bool, cause string) bool {
	if contract.HasFailureSign(Tool, contract.MarkModelGone, cause) {
		a.TurnGaveUp(key, first, cause)
		return true
	}
	return a.GaveUpOnModelGone(key, first, cause)
}
