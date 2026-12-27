// Package catalog fetches, caches, persists, and resolves the connector's
// read-only model catalog from GET /api/v3/connector/catalog.
package catalog

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// Snapshot is an immutable, pre-indexed projection of apiv3.ModelCatalogResponse
// for pure context-window, retired-model, and fallback-list lookups.
type Snapshot struct {
	version           string
	windowSuffixOrder []string
	windowSuffixes    map[string]int
	models            map[string]apiv3.CatalogModel
	modelByAlias      map[string]string
	families          []apiv3.CatalogModelFamily
	familiesByID      map[string]apiv3.CatalogModelFamily
	tools             map[string]apiv3.CatalogTool
	toolByAlias       map[string]string
	providers         map[string]apiv3.CatalogProvider
	retiredByTool     map[string]map[string]bool
}

func NewSnapshot(resp apiv3.ModelCatalogResponse) *Snapshot {
	s := &Snapshot{
		version:        strings.TrimSpace(resp.Version),
		windowSuffixes: make(map[string]int, len(resp.WindowSuffixes)),
		models:         make(map[string]apiv3.CatalogModel, len(resp.Models)),
		modelByAlias:   make(map[string]string, len(resp.Models)),
		families:       make([]apiv3.CatalogModelFamily, 0, len(resp.Families)),
		familiesByID:   make(map[string]apiv3.CatalogModelFamily, len(resp.Families)),
		tools:          make(map[string]apiv3.CatalogTool, len(resp.Tools)),
		toolByAlias:    make(map[string]string, len(resp.Tools)),
		providers:      make(map[string]apiv3.CatalogProvider, len(resp.Providers)),
		retiredByTool:  make(map[string]map[string]bool),
	}
	s.indexWindowSuffixes(resp.WindowSuffixes)
	s.indexProviders(resp.Providers)
	s.indexFamilies(resp.Families)
	s.indexTools(resp.Tools)
	s.indexModels(resp.Models)
	return s
}

func (s *Snapshot) indexProviders(raw map[string]apiv3.CatalogProvider) {
	for k, p := range raw {
		canon := strings.ToLower(strings.TrimSpace(k))
		if canon == "" {
			continue
		}
		s.providers[canon] = apiv3.CatalogProvider{
			DisplayName:  p.DisplayName,
			DefaultScope: strings.ToLower(strings.TrimSpace(p.DefaultScope)),
		}
	}
}

func (s *Snapshot) indexWindowSuffixes(raw map[string]apiv3.CatalogContextWindow) {
	for k, cw := range raw {
		norm := strings.ToLower(strings.TrimSpace(k))
		if norm == "" || cw.Tokens < 1 {
			continue
		}
		s.windowSuffixes[norm] = cw.Tokens
		s.windowSuffixOrder = append(s.windowSuffixOrder, norm)
	}
	sort.Slice(s.windowSuffixOrder, func(i, j int) bool {
		if len(s.windowSuffixOrder[i]) != len(s.windowSuffixOrder[j]) {
			return len(s.windowSuffixOrder[i]) > len(s.windowSuffixOrder[j])
		}
		return s.windowSuffixOrder[i] < s.windowSuffixOrder[j]
	})
}

func (s *Snapshot) indexFamilies(raw []apiv3.CatalogModelFamily) {
	for _, fam := range raw {
		normID := strings.ToLower(strings.TrimSpace(fam.ID))
		normPrefix := strings.ToLower(strings.TrimSpace(fam.Prefix))
		var excludes []string
		for _, ex := range fam.ExcludeSubstrings {
			if clean := strings.ToLower(strings.TrimSpace(ex)); clean != "" {
				excludes = append(excludes, clean)
			}
		}
		copied := apiv3.CatalogModelFamily{
			ID:                normID,
			Prefix:            normPrefix,
			ExcludeSubstrings: excludes,
			Provider:          strings.ToLower(strings.TrimSpace(fam.Provider)),
			QuotaScopes:       maps.Clone(fam.QuotaScopes),
			ContextWindow:     cloneContextWindow(fam.ContextWindow),
		}
		s.families = append(s.families, copied)
		if normID != "" {
			s.familiesByID[normID] = copied
		}
	}
}

func (s *Snapshot) indexTools(raw map[string]apiv3.CatalogTool) {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t := raw[k]
		canon := strings.ToLower(strings.TrimSpace(k))
		if canon == "" {
			continue
		}
		s.tools[canon] = apiv3.CatalogTool{
			DisplayName:               t.DisplayName,
			Family:                    t.Family,
			Icon:                      t.Icon,
			Engine:                    t.Engine,
			NativeProvider:            t.NativeProvider,
			Aliases:                   slices.Clone(t.Aliases),
			MultiProvider:             t.MultiProvider,
			AutoOrder:                 t.AutoOrder,
			Connectable:               t.Connectable,
			AutoRead:                  t.AutoRead,
			DefaultMetricNature:       t.DefaultMetricNature,
			SupportsWorktreeIsolation: t.SupportsWorktreeIsolation,
			AcceptedEfforts:           slices.Clone(t.AcceptedEfforts),
			AcceptsAnyEffort:          t.AcceptsAnyEffort,
			FallbackModels:            slices.Clone(t.FallbackModels),
			DefaultModel:              strings.TrimSpace(t.DefaultModel),
		}
		s.toolByAlias[canon] = canon
	}
	for _, k := range keys {
		canon := strings.ToLower(strings.TrimSpace(k))
		if canon == "" {
			continue
		}
		for _, alias := range raw[k].Aliases {
			a := strings.ToLower(strings.TrimSpace(alias))
			if a == "" {
				continue
			}
			if _, exists := s.toolByAlias[a]; !exists {
				s.toolByAlias[a] = canon
			}
		}
	}
}

func (s *Snapshot) indexModels(raw map[string]apiv3.CatalogModel) {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m := raw[k]
		canon := strings.ToLower(strings.TrimSpace(k))
		if canon == "" {
			continue
		}
		s.models[canon] = apiv3.CatalogModel{
			Provider:       m.Provider,
			Family:         m.Family,
			DisplayName:    m.DisplayName,
			Aliases:        slices.Clone(m.Aliases),
			QuotaScopes:    maps.Clone(m.QuotaScopes),
			RetiredInTools: slices.Clone(m.RetiredInTools),
			ContextWindow:  cloneContextWindow(m.ContextWindow),
		}
		s.modelByAlias[canon] = canon
	}
	for _, k := range keys {
		canon := strings.ToLower(strings.TrimSpace(k))
		if canon == "" {
			continue
		}
		m := raw[k]
		for _, alias := range m.Aliases {
			a := strings.ToLower(strings.TrimSpace(alias))
			if a == "" {
				continue
			}
			if _, exists := s.modelByAlias[a]; !exists {
				s.modelByAlias[a] = canon
			}
		}
		for _, rt := range m.RetiredInTools {
			toolKey := s.canonicalTool(rt)
			if toolKey == "" {
				continue
			}
			if s.retiredByTool[toolKey] == nil {
				s.retiredByTool[toolKey] = make(map[string]bool)
			}
			s.retiredByTool[toolKey][canon] = true
		}
	}
}

func cloneContextWindow(cw *apiv3.CatalogContextWindow) *apiv3.CatalogContextWindow {
	if cw == nil {
		return nil
	}
	cp := *cw
	return &cp
}

func (s *Snapshot) Version() string {
	if s == nil {
		return ""
	}
	return s.version
}

func (s *Snapshot) canonicalTool(tool string) string {
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "" || s == nil {
		return t
	}
	if canon, ok := s.toolByAlias[t]; ok {
		return canon
	}
	return t
}

// ContextWindow resolves the context window in tokens for model following the
// ordered chain: window_suffixes -> exact/alias model -> model family prefix.
// Returns 0 when unknown.
func (s *Snapshot) ContextWindow(model string) int {
	if s == nil {
		return 0
	}
	trimmed := strings.ToLower(strings.TrimSpace(model))
	if trimmed == "" {
		return 0
	}
	base, sufWin, hasSuf := s.stripWindowSuffix(trimmed)
	if hasSuf && sufWin > 0 {
		return validWindow(sufWin)
	}
	shapes := lookupShapes(base)
	for _, shape := range shapes {
		if canon, ok := s.modelByAlias[shape]; ok {
			if spec, exists := s.models[canon]; exists {
				if w := s.modelSpecWindow(spec); w > 0 {
					return w
				}
			}
		}
	}
	for _, shape := range shapes {
		if fam, ok := s.matchFamily(shape); ok && fam.ContextWindow != nil {
			if w := validWindow(fam.ContextWindow.Tokens); w > 0 {
				return w
			}
		}
	}
	return 0
}

func (s *Snapshot) modelSpecWindow(spec apiv3.CatalogModel) int {
	if spec.ContextWindow != nil {
		if w := validWindow(spec.ContextWindow.Tokens); w > 0 {
			return w
		}
	}
	if famKey := strings.ToLower(strings.TrimSpace(spec.Family)); famKey != "" {
		if fam, ok := s.familiesByID[famKey]; ok && fam.ContextWindow != nil {
			return validWindow(fam.ContextWindow.Tokens)
		}
	}
	return 0
}

// IsRetired reports whether model is retired for tool according to
// retired_in_tools, checking exact IDs, aliases, and stripped effort/date shapes.
func (s *Snapshot) IsRetired(tool, model string) bool {
	if s == nil {
		return false
	}
	toolKey := s.canonicalTool(tool)
	retired := s.retiredByTool[toolKey]
	if len(retired) == 0 {
		return false
	}
	trimmed := strings.ToLower(strings.TrimSpace(model))
	if trimmed == "" {
		return false
	}
	base, _, _ := s.stripWindowSuffix(trimmed)
	for _, shape := range lookupShapes(base) {
		if retired[shape] {
			return true
		}
		if canon, ok := s.modelByAlias[shape]; ok && retired[canon] {
			return true
		}
	}
	return false
}

// FallbackModels returns the ordered fallback model list declared for tool,
// excluding retired models and enriching labels and context windows.
func (s *Snapshot) FallbackModels(tool string) []contract.CatalogModel {
	if s == nil {
		return nil
	}
	toolKey := s.canonicalTool(tool)
	spec, ok := s.tools[toolKey]
	if !ok {
		return nil
	}
	rawIDs := spec.FallbackModels
	if len(rawIDs) == 0 && spec.DefaultModel != "" {
		rawIDs = []string{spec.DefaultModel}
	}
	if len(rawIDs) == 0 {
		return nil
	}
	out := make([]contract.CatalogModel, 0, len(rawIDs))
	seen := make(map[string]bool, len(rawIDs))
	for _, rawID := range rawIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		low := strings.ToLower(id)
		if seen[low] || s.IsRetired(toolKey, id) {
			continue
		}
		seen[low] = true
		entry := contract.CatalogModel{
			ID:      id,
			Label:   s.displayLabel(id),
			Default: spec.DefaultModel != "" && strings.EqualFold(id, spec.DefaultModel),
			Window:  s.ContextWindow(id),
		}
		out = append(out, entry)
		if len(out) >= contract.MaxModels {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Snapshot) displayLabel(model string) string {
	base, _, _ := s.stripWindowSuffix(strings.ToLower(strings.TrimSpace(model)))
	for _, shape := range lookupShapes(base) {
		if canon, ok := s.modelByAlias[shape]; ok {
			if spec, exists := s.models[canon]; exists && strings.TrimSpace(spec.DisplayName) != "" {
				return strings.TrimSpace(contract.Truncate(strings.Join(strings.Fields(spec.DisplayName), " "), contract.MaxModelLabel))
			}
		}
	}
	return ""
}

func (s *Snapshot) stripWindowSuffix(modelLower string) (string, int, bool) {
	for _, suf := range s.windowSuffixOrder {
		if strings.HasSuffix(modelLower, suf) {
			return strings.TrimSuffix(modelLower, suf), s.windowSuffixes[suf], true
		}
	}
	return modelLower, 0, false
}

func (s *Snapshot) matchFamily(shape string) (apiv3.CatalogModelFamily, bool) {
	if shape == "" {
		return apiv3.CatalogModelFamily{}, false
	}
	for _, fam := range s.families {
		if fam.Prefix == "" || !strings.HasPrefix(shape, fam.Prefix) {
			continue
		}
		excluded := false
		for _, sub := range fam.ExcludeSubstrings {
			if strings.Contains(shape, sub) {
				excluded = true
				break
			}
		}
		if !excluded {
			return fam, true
		}
	}
	return apiv3.CatalogModelFamily{}, false
}

func (s *Snapshot) QuotaScope(tool, modelID, provider string) string {
	if s == nil {
		return ""
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		if t, ok := s.tools[s.canonicalTool(tool)]; ok {
			prov = strings.ToLower(strings.TrimSpace(t.NativeProvider))
		}
	}
	bare := strings.ToLower(strings.TrimSpace(modelID))
	bare, _, _ = s.stripWindowSuffix(bare)
	for _, shape := range lookupShapes(bare) {
		if canon, ok := s.modelByAlias[shape]; ok {
			if m, ok := s.models[canon]; ok {
				if scope, has := m.QuotaScopes[prov]; has {
					return strings.ToLower(strings.TrimSpace(scope))
				}
			}
		}
	}
	for _, shape := range lookupShapes(bare) {
		if fam, ok := s.matchFamily(shape); ok {
			if scope, has := fam.QuotaScopes[prov]; has {
				return strings.ToLower(strings.TrimSpace(scope))
			}
		}
	}
	if p, ok := s.providers[prov]; ok {
		return p.DefaultScope
	}
	return ""
}

func lookupShapes(base string) []string {
	if base == "" {
		return nil
	}
	roots := []string{base}
	if idx := strings.LastIndexByte(base, '/'); idx >= 0 && idx+1 < len(base) {
		roots = append(roots, base[idx+1:])
	}
	out := make([]string, 0, len(roots)*4)
	seen := make(map[string]bool, len(roots)*4)
	add := func(v string) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, r := range roots {
		add(r)
	}
	for _, r := range roots {
		if d := stripDateSuffix(r); d != r {
			add(d)
		}
	}
	for _, r := range roots {
		if e := stripEffortSuffix(r); e != r {
			add(e)
		}
	}
	for _, r := range roots {
		if d := stripDateSuffix(r); d != r {
			if e := stripEffortSuffix(d); e != d {
				add(e)
			}
		}
	}
	return out
}

func stripEffortSuffix(s string) string {
	for _, eff := range apiv3.AllEffortLevels() {
		suf := "-" + string(eff)
		if strings.HasSuffix(s, suf) {
			return strings.TrimSuffix(s, suf)
		}
	}
	return s
}

func stripDateSuffix(s string) string {
	if len(s) > 9 && s[len(s)-9] == '-' {
		digits := s[len(s)-8:]
		for i := 0; i < 8; i++ {
			if digits[i] < '0' || digits[i] > '9' {
				return s
			}
		}
		return s[:len(s)-9]
	}
	return s
}

func validWindow(tokens int) int {
	if tokens < 1 || tokens > contract.MaxModelWindow {
		return 0
	}
	return tokens
}
