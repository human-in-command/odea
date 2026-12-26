package gemini

// agy's models.
//
//   - The catalog: `agy models` (`id<TAB>label`, measured on a Linux server: 27
//     models, the effort in the identifier — `gemini-4-argon-high`), kept in memory
//     as long as the binary does not change (six hours at most); a failure is not
//     retried before five minutes and keeps the last list read; never read: the
//     default alone. The tool's section in the machine configuration can replace
//     everything ("modeles").
//   - The default: DefaultModel (Gemini 4 Argon High), not agy's.
//   - The turn's model: that of the spawn (agy sets it on each turn; the
//     end-of-turn JSON does not repeat it).

import (
	"os"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// Rates of the catalog cache.
const (
	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

// modelRe: a model identifier as the CLI writes it and as Odea accepts it (the
// server's `RE_MODELE`).
var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\[\]-]{0,99}$`)

// invisibles: the zero-width characters the CLI leaves at the end of some labels
// (U+200B measured), and their neighbors.
var invisibles = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")

const defaultModelWindow = 1_048_576

var _ contract.CatalogConsumer = (*Agent)(nil)

// WireCatalog implements contract.CatalogConsumer.
func (a *Agent) WireCatalog(r contract.CatalogReader) {
	a.mmu.Lock()
	a.catalog = r
	a.mmu.Unlock()
}

// ModelWindow (pure): minimal pre-fetch fallback window for DefaultModel, 0 otherwise.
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

// fallbackModels: minimal safe fallback when the CLI and catalog have never answered.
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

// outputModels: the catalog read from `agy models` without a server catalog.
func outputModels(output string) []contract.CatalogModel {
	return outputModelsWithCatalog(output, nil)
}

// outputModelsWithCatalog: the catalog read from `agy models` — the readable
// `id<TAB>label` lines, in the CLI's order, without duplicates or retired models,
// contract.MaxModels at most; the default is DefaultModel if it is there, otherwise
// the first one. Each entry carries its window when known.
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

// readCLIModels: `<binary> models`, its standard output.
func readCLIModels(bin string) (string, error) {
	cmd, end := machine.CommandWithTimeout(30*time.Second, bin, "models")
	defer end()
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

// CatalogModels: contract.ModelCatalog. The machine configuration first,
// then the CLI (cached with catalog windows/retired filtering), the fallback last.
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

// noteModel: the model of the finished turn (that of the spawn), kept and
// persisted if it changes.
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

// ReadModel: contract.ReadsModel — the model of the last finished turn, otherwise
// that of the spawn (known from the start: agy sets it on each turn; a Gemini check
// saw it "unknown" during the whole first turn).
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

// reEffort: the effort at the end of an agy identifier (`gemini-4-argon-high`).
var reEffort = regexp.MustCompile(`-(low|medium|high|xhigh|max)$`)

// ModelEffort (pure): the effort carried by the identifier ("": none — an
// Orchestrator, whose effort cannot be set).
func ModelEffort(m string) string {
	if x := reEffort.FindStringSubmatch(m); x != nil {
		return x[1]
	}
	return ""
}

// ReadReasoning: contract.ReadsReasoning — the effort of the served model.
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

// ReadModelCondition: contract.ReadsModel.
func (*Agent) ReadModelCondition(*contract.LocalSession) string { return "" }

// OutOfCreditSign: does the error of a Gemini turn carry a sign of an
// exhausted quota or rate limit? Pure.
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
