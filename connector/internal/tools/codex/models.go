package codex

// The catalog is the daemon's model/list when joined, else the tool's own cache; the machine configuration can replace it.
// A read is kept six hours; a failure is not retried for five minutes. The spawn's model and effort are repeated on every turn.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

const ModelListMethod = "model/list"

// Rates of the catalog cache, as for the other adapters: the daemon list and the local cache both change slowly.
const (
	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

// A model identifier as Odea accepts it (the server's `RE_MODELE`); the slugs of the local cache match it.
var modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\[\]-]{0,99}$`)

// The two sources spell the same facts differently across daemon versions: every known spelling is read; unknown fields are ignored.
type modelEntry struct {
	Slug               string `json:"slug"`
	ID                 string `json:"id"`
	Model              string `json:"model"`
	Name               string `json:"name"`
	DisplayName        string `json:"displayName"`
	DisplayNameSnake   string `json:"display_name"`
	Label              string `json:"label"`
	Visibility         string `json:"visibility"`
	Default            *bool  `json:"default"`
	IsDefault          *bool  `json:"isDefault"`
	IsDefaultSnake     *bool  `json:"is_default"`
	ContextWindow      *int64 `json:"contextWindow"`
	MaxContextWindow   *int64 `json:"maxContextWindow"`
	ContextWindowSnake *int64 `json:"context_window"`
	MaxContextSnake    *int64 `json:"max_context_window"`
}

// ok is false for an unusable identifier, and for an entry whose visibility is not `list`: the daemon's list and the local cache both carry hidden entries.
func (e modelEntry) catalog() (contract.CatalogModel, bool) {
	id := strings.TrimSpace(firstStr(e.Slug, e.ID, e.Model, e.Name))
	if !modelRe.MatchString(id) {
		return contract.CatalogModel{}, false
	}
	if v := strings.TrimSpace(e.Visibility); v != "" && v != "list" {
		return contract.CatalogModel{}, false
	}
	label := firstStr(e.DisplayName, e.DisplayNameSnake, e.Label)
	if label == "" && e.Name != "" && e.Name != id {
		label = e.Name
	}
	label = strings.TrimSpace(contract.Truncate(strings.Join(strings.Fields(label), " "), contract.MaxModelLabel))
	def := false
	for _, p := range []*bool{e.Default, e.IsDefault, e.IsDefaultSnake} {
		if p != nil && *p {
			def = true
		}
	}
	window := 0
	for _, p := range []*int64{e.ContextWindow, e.MaxContextWindow, e.ContextWindowSnake, e.MaxContextSnake} {
		if p != nil && *p >= 1 && *p <= contract.MaxModelWindow {
			window = int(*p)
			break
		}
	}
	return contract.CatalogModel{ID: id, Label: label, Default: def, Window: window}, true
}

func firstStr(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func modelListEntries(raw json.RawMessage) []modelEntry {
	var env struct {
		Data   []json.RawMessage `json:"data"`
		Models []json.RawMessage `json:"models"`
	}
	_ = json.Unmarshal(raw, &env)
	items := env.Data
	if len(items) == 0 {
		items = env.Models
	}
	if len(items) == 0 {
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) == nil {
			items = arr
		}
	}
	out := make([]modelEntry, 0, len(items))
	for _, it := range items {
		var e modelEntry
		if json.Unmarshal(it, &e) == nil {
			out = append(out, e)
			continue
		}
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, modelEntry{Slug: s})
		}
	}
	return out
}

// The default is the one the source announces, else the first listed.
func catalogFromEntries(entries []modelEntry) []contract.CatalogModel {
	var out []contract.CatalogModel
	seen := map[string]bool{}
	for _, e := range entries {
		m, ok := e.catalog()
		if !ok || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
		if len(out) >= contract.MaxModels {
			break
		}
	}
	hasDef := false
	for _, m := range out {
		if m.Default {
			hasDef = true
			break
		}
	}
	if !hasDef && len(out) > 0 {
		out[0].Default = true
	}
	return out
}

func cacheModels(data []byte) []contract.CatalogModel {
	return catalogFromEntries(modelListEntries(data))
}

func daemonModelsPage(raw json.RawMessage) ([]modelEntry, string) {
	var env struct {
		NextCursor string `json:"nextCursor"`
	}
	_ = json.Unmarshal(raw, &env)
	return modelListEntries(raw), env.NextCursor
}

// Order: the machine configuration first, then the daemon's list (cached), the local cache, nothing last.
func (c *Codex) CatalogModels() []contract.CatalogModel {
	if l := contract.ConfModels(c.conf); l != nil {
		return l
	}
	c.mmu.Lock()
	defer c.mmu.Unlock()
	fresh := len(c.modelsRead) > 0 && time.Since(c.modelsTriedAt) < modelsFreshness
	if !fresh && (c.modelsTriedAt.IsZero() || time.Since(c.modelsTriedAt) >= modelsRetry) {
		if l, err := c.readCatalog(); len(l) > 0 {
			c.modelsRead = l
		} else if err != nil {
			c.say("model catalog not re-read: " + contract.Truncate(err.Error(), 200))
		}
		c.modelsTriedAt = time.Now()
	}
	return append([]contract.CatalogModel(nil), c.modelsRead...)
}

// Read again at the next declaration: a list read while the connection was cut is only the fallback.
func (c *Codex) RefreshModels() {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	c.modelsRead, c.modelsTriedAt = nil, time.Time{}
}

func (c *Codex) readCatalog() ([]contract.CatalogModel, error) {
	l, daemonErr := c.readDaemonModels()
	if len(l) > 0 {
		return l, nil
	}
	b, err := os.ReadFile(filepath.Join(c.home, "models_cache.json"))
	if err != nil {
		switch {
		case daemonErr != nil:
			return nil, fmt.Errorf("%v; local cache: %v", daemonErr, err)
		default:
			return nil, err
		}
	}
	if l := cacheModels(b); len(l) > 0 {
		return l, nil
	}
	if daemonErr != nil {
		return nil, daemonErr
	}
	return nil, fmt.Errorf("no readable model in %s", filepath.Join(c.home, "models_cache.json"))
}

func (c *Codex) readDaemonModels() ([]contract.CatalogModel, error) {
	d := c.daemonIfStarted()
	if d == nil {
		return nil, fmt.Errorf("Codex daemon not joined")
	}
	if ready, _, _ := d.State(); !ready {
		return nil, ErrDaemonMissing
	}
	type modelListParams struct {
		Cursor string `json:"cursor,omitempty"`
	}
	var params modelListParams
	var entries []modelEntry
	for page := 0; page < 32; page++ {
		raw, err := d.Do(ModelListMethod, params, requestTimeout)
		if err != nil {
			return nil, err
		}
		list, next := daemonModelsPage(raw)
		entries = append(entries, list...)
		if next == "" {
			break
		}
		params = modelListParams{Cursor: next}
	}
	return catalogFromEntries(entries), nil
}

func (c *Codex) ReadModel(s *contract.LocalSession) (string, error) {
	if s == nil {
		return "", nil
	}
	if d := c.daemonIfStarted(); d != nil {
		if ready, _, _ := d.State(); ready {
			if th, err := d.ReadThread(s.Key); err == nil {
				if m := strings.TrimSpace(th.Model); m != "" {
					return m, nil
				}
			}
		}
	}
	if r, ok := readLaunchRecord(c.mailboxes, s.Key); ok {
		return strings.TrimSpace(r.Model), nil
	}
	return "", nil
}

func (*Codex) ReadModelCondition(*contract.LocalSession) string { return "" }

// Empty for a thread this connector did not spawn, or that asked for neither. Repeated on each following turn (daemon.go, Deposit).
func (c *Codex) spawnModelEffort(thread string) (model, effort string) {
	if r, ok := readLaunchRecord(c.mailboxes, thread); ok {
		return strings.TrimSpace(r.Model), strings.TrimSpace(r.Effort)
	}
	return "", ""
}

var _ contract.ModelCatalog = (*Codex)(nil)
var _ contract.ModelsRefresher = (*Codex)(nil)
var _ contract.ReadsModel = (*Codex)(nil)
