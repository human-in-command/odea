package cursor

// The catalog comes from `cursor-agent models`, kept while the binary does not change; a failure is not retried before five minutes. Never read: `auto` alone, the CLI default.
// The turn's model is the "Auto routed to …" line of its result: the end-of-turn JSON has no model field.
// No spawn mode: every spawned session works as a full agent (a decision).

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

const (
	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

const AutoModel = "auto"

// As the CLI writes a model identifier, and as the server's `RE_MODELE` accepts it.
var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\[\]-]{0,99}$`)

// invisibles: the zero-width characters the CLI leaves at the end of some
// labels (U+200B measured), and their neighbors.
var invisibles = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")

func fallbackModels() []contract.CatalogModel {
	return []contract.CatalogModel{{ID: AutoModel, Label: "Auto", Default: true}}
}

func outputModels(output string) []contract.CatalogModel {
	var out []contract.CatalogModel
	seenSet := map[string]bool{}
	fallback := false
	lines := strings.Split(turnspine.StripANSI(output), "\n")
	skipFast := countModels(lines) > contract.MaxModels
	for _, l := range lines {
		id, label, ok := strings.Cut(strings.TrimSpace(invisibles.Replace(l)), " - ")
		id = strings.TrimSpace(id)
		if !ok || !modelRe.MatchString(id) || seenSet[id] {
			continue
		}
		// A list that would be cut at MaxModels loses its `-fast` variants first: Odea never
		// picks them by itself (they stay when there is room: a launch can still name one).
		if skipFast && strings.HasSuffix(strings.ToLower(id), "-fast") {
			continue
		}
		if len(out) >= contract.MaxModels {
			break
		}
		label = strings.Join(strings.Fields(label), " ")
		mark := false
		if b, ok := strings.CutSuffix(label, "(default)"); ok {
			label, mark = strings.TrimSpace(b), true
		}
		m := contract.CatalogModel{ID: id, Label: strings.TrimSpace(contract.Truncate(label, contract.MaxModelLabel)),
			Window: LabelWindow(label)}
		if mark && !fallback {
			m.Default, fallback = true, true
		}
		seenSet[id] = true
		out = append(out, m)
	}
	if !fallback {
		for i := range out {
			if out[i].ID == AutoModel {
				out[i].Default = true
				break
			}
		}
	}
	return out
}

func countModels(lines []string) int {
	seen := map[string]bool{}
	for _, l := range lines {
		id, _, ok := strings.Cut(strings.TrimSpace(invisibles.Replace(l)), " - ")
		if id = strings.TrimSpace(id); ok && modelRe.MatchString(id) {
			seen[id] = true
		}
	}
	return len(seen)
}

var windowRe = regexp.MustCompile(`\b(\d+(?:\.\d+)?)([KM])\b`)

func LabelWindow(label string) int {
	m := windowRe.FindStringSubmatch(label)
	if m == nil {
		return 0
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil || n <= 0 {
		return 0
	}
	if m[2] == "M" {
		return int(n * 1_000_000)
	}
	return int(n * 1_000)
}

func readCLIModels(bin string) (string, error) {
	cmd, end := machine.CommandWithTimeout(30*time.Second, bin, "models")
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func (a *Agent) CatalogModels() []contract.CatalogModel {
	if l := contract.ConfModels(a.Conf); l != nil {
		return l
	}
	bin := a.binary("")
	var modTime time.Time
	if st, err := os.Stat(bin); bin != "" && err == nil {
		modTime = st.ModTime()
	}
	a.mmu.Lock()
	defer a.mmu.Unlock()
	changed := bin != a.binaryModels || !modTime.Equal(a.modelsModTime)
	freshEnough := len(a.modelsRead) > 0 && !changed && time.Since(a.modelsTriedAt) < modelsFreshness
	if bin != "" && !freshEnough && (changed || time.Since(a.modelsTriedAt) >= modelsRetry) && a.readModels != nil {
		output, err := a.readModels(bin)
		if l := outputModels(output); err == nil && len(l) > 0 {
			a.modelsRead = l
		} else {
			a.journal("models not re-read (cursor-agent models: %s, %d readable line(s))", turnspine.ExitCode(err), len(l))
		}
		a.binaryModels, a.modelsModTime, a.modelsTriedAt = bin, modTime, time.Now()
	}
	if len(a.modelsRead) == 0 {
		return fallbackModels()
	}
	return append([]contract.CatalogModel(nil), a.modelsRead...)
}

func (a *Agent) RefreshModels() {
	a.mmu.Lock()
	defer a.mmu.Unlock()
	a.modelsRead, a.modelsTriedAt = nil, time.Time{}
}

var routeRe = regexp.MustCompile(`(?m)^[ \t]*>?[ \t]*Auto routed to (.+?)[ \t]*$`)

var outsideModelRe = regexp.MustCompile(`[^a-z0-9._:/@+-]+`)

func routedModel(text string) string {
	m := routeRe.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	s := outsideModelRe.ReplaceAllString(strings.ToLower(m[1]), "-")
	s = strings.TrimFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	s = strings.TrimRight(contract.Truncate(s, 100), "-")
	if !modelRe.MatchString(s) {
		return ""
	}
	return s
}

func (a *Agent) noteModel(c *conversation, text string) {
	m := routedModel(text)
	a.Mu.Lock()
	if m == "" && c.Model != AutoModel {
		m = c.Model
	}
	changed := m != "" && m != c.TurnModel
	if changed {
		c.TurnModel = m
	}
	a.Mu.Unlock()
	if changed {
		a.persist()
	}
}

func (a *Agent) ReadModel(s *contract.LocalSession) (string, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if c := a.Convs[s.Key]; c != nil {
		return c.TurnModel, nil
	}
	return "", nil
}

func (*Agent) ReadModelCondition(*contract.LocalSession) string { return "" }
