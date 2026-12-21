package domain

import "strings"

// DeclaredModelWindow is a model context window entry reported by a host connector
// inside installations.capabilities->'models'.
type DeclaredModelWindow struct {
	ID     string
	Window int
}

// ResolvedWindow describes a resolved context window along with its provenance.
type ResolvedWindow struct {
	Value       *int
	Source      string
	Reliability string
	Note        string
}

// ResolveContextWindow applies the ordered provenance chain using the active catalog:
// 1. Explicit adapter-reported context_max ("adapter" / "observed")
// 2. Host-declared model window from installation capabilities ("connector" / empty)
// 3. Catalog window suffix such as "[1m]" ("modele" / suffix reliability)
// 4. Exact catalog model ("catalogue" / entry reliability)
// 5. Catalog model family prefix ("family" / family reliability)
// 6. Unknown (nil window).
func ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	return ActiveModelCatalog().ResolveContextWindow(model, explicitMax, declared)
}

// ResolveContextWindow resolves the context window and provenance for model
// against c, explicitMax, and host-declared windows.
func (c *ModelCatalog) ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	if explicitMax != nil && *explicitMax > 0 {
		v := *explicitMax
		return ResolvedWindow{
			Value:       &v,
			Source:      "adapter",
			Reliability: string(CatalogReliabilityObserved),
		}
	}
	trimmed := strings.TrimSpace(model)
	if w, ok := c.lookupDeclaredWindow(trimmed, declared); ok {
		v := w
		return ResolvedWindow{
			Value:  &v,
			Source: "connector",
		}
	}
	if spec, ok := c.lookupWindowSuffix(trimmed); ok {
		v := spec.Tokens
		return ResolvedWindow{
			Value:       &v,
			Source:      "modele",
			Reliability: string(spec.Reliability),
			Note:        spec.Source,
		}
	}
	if spec, ok := c.lookupCatalogModelWindow(trimmed); ok {
		v := spec.Tokens
		return ResolvedWindow{
			Value:       &v,
			Source:      "catalogue",
			Reliability: string(spec.Reliability),
			Note:        spec.Source,
		}
	}
	if fam, ok := c.lookupFamilyWindow(trimmed); ok {
		return fam
	}
	note := ""
	if trimmed != "" {
		note = "unknown window (neither measured, catalogued, nor matched by a known family)"
	}
	return ResolvedWindow{Note: note}
}

func (c *ModelCatalog) stripWindowSuffix(modelLower string) (base string, matched ContextWindowSpec, ok bool) {
	if c == nil {
		return modelLower, ContextWindowSpec{}, false
	}
	for _, suf := range c.windowSuffixOrder {
		if strings.HasSuffix(modelLower, suf) {
			return strings.TrimSuffix(modelLower, suf), c.WindowSuffixes[suf], true
		}
	}
	return modelLower, ContextWindowSpec{}, false
}

func (c *ModelCatalog) normalizeModelWindowKey(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	base, _, _ := c.stripWindowSuffix(m)
	return base
}

func (c *ModelCatalog) lookupWindowSuffix(model string) (ContextWindowSpec, bool) {
	if model == "" {
		return ContextWindowSpec{}, false
	}
	_, spec, ok := c.stripWindowSuffix(strings.ToLower(strings.TrimSpace(model)))
	if !ok || spec.Tokens < 1 {
		return ContextWindowSpec{}, false
	}
	return spec, true
}

func (c *ModelCatalog) lookupDeclaredWindow(model string, declared []DeclaredModelWindow) (int, bool) {
	if model == "" || len(declared) == 0 {
		return 0, false
	}
	m := c.normalizeModelWindowKey(model)
	shapes := make(map[string]struct{}, 4)
	for _, s := range modelWindowLookupShapes(m) {
		shapes[s] = struct{}{}
	}
	for _, d := range declared {
		if d.Window < 1 || d.ID == "" {
			continue
		}
		for _, ds := range modelWindowLookupShapes(c.normalizeModelWindowKey(d.ID)) {
			if _, ok := shapes[ds]; ok {
				return d.Window, true
			}
		}
	}
	return 0, false
}

func (c *ModelCatalog) lookupCatalogModelWindow(model string) (ContextWindowSpec, bool) {
	if model == "" || c == nil {
		return ContextWindowSpec{}, false
	}
	m := c.normalizeModelWindowKey(model)
	for _, shape := range modelWindowLookupShapes(m) {
		if _, spec, ok := c.Model(shape); ok && spec.ContextWindow != nil && spec.ContextWindow.Tokens > 0 {
			return *spec.ContextWindow, true
		}
	}
	return ContextWindowSpec{}, false
}

func (c *ModelCatalog) lookupFamilyWindow(model string) (ResolvedWindow, bool) {
	if model == "" || c == nil {
		return ResolvedWindow{}, false
	}
	m := c.normalizeModelWindowKey(model)
	rawShapes := modelWindowLookupShapes(m)
	for _, s := range rawShapes {
		clean := stripEffortSuffix(s)
		if fam, ok := c.MatchFamily(clean); ok && fam.ContextWindow != nil && fam.ContextWindow.Tokens > 0 {
			v := fam.ContextWindow.Tokens
			return ResolvedWindow{
				Value:       &v,
				Source:      "family",
				Reliability: string(fam.ContextWindow.Reliability),
				Note:        fam.ContextWindow.Source,
			}, true
		}
	}
	return ResolvedWindow{}, false
}

func modelWindowLookupShapes(m string) []string {
	out := []string{m}
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 && idx+1 < len(m) {
		out = append(out, m[idx+1:])
	}
	baseLen := len(out)
	for i := 0; i < baseLen; i++ {
		if base := stripDateSuffix(out[i]); base != out[i] {
			out = append(out, base)
		}
	}
	return out
}

func stripEffortSuffix(s string) string {
	for _, eff := range AllEffortLevels() {
		suf := "-" + string(eff)
		if strings.HasSuffix(s, suf) {
			return strings.TrimSuffix(s, suf)
		}
	}
	return s
}
