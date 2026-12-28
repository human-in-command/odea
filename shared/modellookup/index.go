package modellookup

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"odea/shared/apiv3"
)

type Index struct {
	version           string
	canonicalPrefixes []string
	windowSuffixOrder []string
	windowSuffixes    map[string]apiv3.CatalogContextWindow
	models            map[string]apiv3.CatalogModel
	modelByAlias      map[string]string
	families          []apiv3.CatalogModelFamily
	familiesByID      map[string]apiv3.CatalogModelFamily
	tools             map[string]apiv3.CatalogTool
	toolByAlias       map[string]string
	providers         map[string]apiv3.CatalogProvider
	retiredByTool     map[string]map[string]bool
}

func NewIndex(resp apiv3.ModelCatalogResponse) *Index {
	idx := &Index{
		version:        strings.TrimSpace(resp.Version),
		windowSuffixes: make(map[string]apiv3.CatalogContextWindow, len(resp.WindowSuffixes)),
		models:         make(map[string]apiv3.CatalogModel, len(resp.Models)),
		modelByAlias:   make(map[string]string, len(resp.Models)),
		families:       make([]apiv3.CatalogModelFamily, 0, len(resp.Families)),
		familiesByID:   make(map[string]apiv3.CatalogModelFamily, len(resp.Families)),
		tools:          make(map[string]apiv3.CatalogTool, len(resp.Tools)),
		toolByAlias:    make(map[string]string, len(resp.Tools)),
		providers:      make(map[string]apiv3.CatalogProvider, len(resp.Providers)),
		retiredByTool:  make(map[string]map[string]bool),
	}
	idx.indexCanonicalPrefixes(resp.CanonicalPrefixes)
	idx.indexWindowSuffixes(resp.WindowSuffixes)
	idx.indexProviders(resp.Providers)
	idx.indexFamilies(resp.Families)
	idx.indexTools(resp.Tools)
	idx.indexModels(resp.Models)
	return idx
}

func HasContent(resp apiv3.ModelCatalogResponse) bool {
	return resp.Version != "" ||
		len(resp.WindowSuffixes) > 0 ||
		len(resp.Providers) > 0 ||
		len(resp.Tools) > 0 ||
		len(resp.Families) > 0 ||
		len(resp.Models) > 0
}

func (idx *Index) indexCanonicalPrefixes(raw []string) {
	seen := make(map[string]bool, len(raw))
	for _, prefix := range raw {
		norm := strings.ToLower(strings.TrimSpace(prefix))
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		idx.canonicalPrefixes = append(idx.canonicalPrefixes, norm)
	}
}

func (idx *Index) indexProviders(raw map[string]apiv3.CatalogProvider) {
	for key, prov := range raw {
		canon := strings.ToLower(strings.TrimSpace(key))
		if canon == "" {
			continue
		}
		idx.providers[canon] = apiv3.CatalogProvider{
			DisplayName:  prov.DisplayName,
			ScopeOrder:   slices.Clone(prov.ScopeOrder),
			DefaultScope: strings.ToLower(strings.TrimSpace(prov.DefaultScope)),
		}
	}
}

func (idx *Index) indexWindowSuffixes(raw map[string]apiv3.CatalogContextWindow) {
	for key, win := range raw {
		norm := strings.ToLower(strings.TrimSpace(key))
		if norm == "" || win.Tokens < 1 {
			continue
		}
		idx.windowSuffixes[norm] = win
		idx.windowSuffixOrder = append(idx.windowSuffixOrder, norm)
	}
	sort.Slice(idx.windowSuffixOrder, func(i, j int) bool {
		if len(idx.windowSuffixOrder[i]) != len(idx.windowSuffixOrder[j]) {
			return len(idx.windowSuffixOrder[i]) > len(idx.windowSuffixOrder[j])
		}
		return idx.windowSuffixOrder[i] < idx.windowSuffixOrder[j]
	})
}

func (idx *Index) indexFamilies(raw []apiv3.CatalogModelFamily) {
	for _, fam := range raw {
		normID := strings.ToLower(strings.TrimSpace(fam.ID))
		normPrefix := strings.ToLower(strings.TrimSpace(fam.Prefix))
		var excludes []string
		for _, excl := range fam.ExcludeSubstrings {
			if clean := strings.ToLower(strings.TrimSpace(excl)); clean != "" {
				excludes = append(excludes, clean)
			}
		}
		copied := apiv3.CatalogModelFamily{
			ID:                normID,
			Prefix:            normPrefix,
			ExcludeSubstrings: excludes,
			Provider:          strings.ToLower(strings.TrimSpace(fam.Provider)),
			QuotaScopes:       normalizeScopeMap(fam.QuotaScopes),
			ContextWindow:     cloneContextWindow(fam.ContextWindow),
		}
		idx.families = append(idx.families, copied)
		if normID != "" {
			idx.familiesByID[normID] = copied
		}
	}
}

func (idx *Index) indexTools(raw map[string]apiv3.CatalogTool) {
	keys := sortedKeys(raw)
	for _, key := range keys {
		tool := raw[key]
		canon := strings.ToLower(strings.TrimSpace(key))
		if canon == "" {
			continue
		}
		idx.tools[canon] = apiv3.CatalogTool{
			DisplayName:               tool.DisplayName,
			Family:                    tool.Family,
			Icon:                      tool.Icon,
			Engine:                    tool.Engine,
			NativeProvider:            strings.ToLower(strings.TrimSpace(tool.NativeProvider)),
			Account:                   tool.Account,
			Aliases:                   slices.Clone(tool.Aliases),
			MultiProvider:             tool.MultiProvider,
			AutoOrder:                 tool.AutoOrder,
			Connectable:               tool.Connectable,
			AutoRead:                  tool.AutoRead,
			DefaultMetricNature:       tool.DefaultMetricNature,
			SupportsWorktreeIsolation: tool.SupportsWorktreeIsolation,
			AcceptedEfforts:           slices.Clone(tool.AcceptedEfforts),
			AcceptsAnyEffort:          tool.AcceptsAnyEffort,
			FallbackModels:            slices.Clone(tool.FallbackModels),
			DefaultModel:              strings.TrimSpace(tool.DefaultModel),
		}
		idx.toolByAlias[canon] = canon
	}
	for _, key := range keys {
		canon := strings.ToLower(strings.TrimSpace(key))
		if canon == "" {
			continue
		}
		for _, alias := range raw[key].Aliases {
			norm := strings.ToLower(strings.TrimSpace(alias))
			if norm == "" {
				continue
			}
			if _, exists := idx.toolByAlias[norm]; !exists {
				idx.toolByAlias[norm] = canon
			}
		}
	}
}

func (idx *Index) indexModels(raw map[string]apiv3.CatalogModel) {
	keys := sortedKeys(raw)
	for _, key := range keys {
		model := raw[key]
		canon := strings.ToLower(strings.TrimSpace(key))
		if canon == "" {
			continue
		}
		idx.models[canon] = apiv3.CatalogModel{
			Provider:       strings.ToLower(strings.TrimSpace(model.Provider)),
			Family:         strings.ToLower(strings.TrimSpace(model.Family)),
			DisplayName:    model.DisplayName,
			Aliases:        slices.Clone(model.Aliases),
			QuotaScopes:    normalizeScopeMap(model.QuotaScopes),
			RetiredInTools: slices.Clone(model.RetiredInTools),
			ContextWindow:  cloneContextWindow(model.ContextWindow),
		}
		idx.modelByAlias[canon] = canon
	}
	for _, key := range keys {
		canon := strings.ToLower(strings.TrimSpace(key))
		if canon == "" {
			continue
		}
		model := raw[key]
		for _, alias := range model.Aliases {
			norm := strings.ToLower(strings.TrimSpace(alias))
			if norm == "" {
				continue
			}
			if _, exists := idx.modelByAlias[norm]; !exists {
				idx.modelByAlias[norm] = canon
			}
		}
		for _, retiredTool := range model.RetiredInTools {
			toolKey := idx.CanonicalTool(retiredTool)
			if toolKey == "" {
				continue
			}
			if idx.retiredByTool[toolKey] == nil {
				idx.retiredByTool[toolKey] = make(map[string]bool)
			}
			idx.retiredByTool[toolKey][canon] = true
		}
	}
}

func (idx *Index) Version() string {
	if idx == nil {
		return ""
	}
	return idx.version
}

func (idx *Index) CanonicalTool(tool string) string {
	norm := strings.ToLower(strings.TrimSpace(tool))
	if norm == "" || idx == nil {
		return norm
	}
	if canon, ok := idx.toolByAlias[norm]; ok {
		return canon
	}
	return norm
}

func (idx *Index) Tool(tool string) (apiv3.CatalogTool, bool) {
	if idx == nil {
		return apiv3.CatalogTool{}, false
	}
	spec, ok := idx.tools[idx.CanonicalTool(tool)]
	return spec, ok
}

func (idx *Index) CanonicalID(model string) string {
	if idx == nil {
		return CanonicalID(model, nil)
	}
	return CanonicalID(model, idx.canonicalPrefixes)
}

func (idx *Index) StripWindowSuffix(model string) (string, apiv3.CatalogContextWindow, bool) {
	norm := strings.ToLower(strings.TrimSpace(model))
	if norm == "" || idx == nil {
		return norm, apiv3.CatalogContextWindow{}, false
	}
	for _, suf := range idx.windowSuffixOrder {
		if strings.HasSuffix(norm, suf) {
			return strings.TrimSpace(strings.TrimSuffix(norm, suf)), idx.windowSuffixes[suf], true
		}
	}
	return norm, apiv3.CatalogContextWindow{}, false
}

func (idx *Index) LookupShapes(model string) []string {
	if idx == nil {
		return buildLookupShapes(strings.ToLower(strings.TrimSpace(model)), nil)
	}
	base, _, _ := idx.StripWindowSuffix(model)
	return buildLookupShapes(base, idx.canonicalPrefixes)
}

func (idx *Index) ExactModel(shape string) (string, apiv3.CatalogModel, bool) {
	if idx == nil || shape == "" {
		return "", apiv3.CatalogModel{}, false
	}
	if canon, ok := idx.modelByAlias[shape]; ok {
		if spec, exists := idx.models[canon]; exists {
			return canon, spec, true
		}
	}
	return "", apiv3.CatalogModel{}, false
}

func (idx *Index) LookupModel(model string) (string, apiv3.CatalogModel, bool) {
	if idx == nil {
		return "", apiv3.CatalogModel{}, false
	}
	for _, shape := range idx.LookupShapes(model) {
		if canon, spec, ok := idx.ExactModel(shape); ok {
			return canon, spec, true
		}
	}
	return "", apiv3.CatalogModel{}, false
}

func (idx *Index) MatchFamilyShape(shape string) (apiv3.CatalogModelFamily, bool) {
	if idx == nil || shape == "" {
		return apiv3.CatalogModelFamily{}, false
	}
	for _, fam := range idx.families {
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

func (idx *Index) MatchFamily(model string) (apiv3.CatalogModelFamily, bool) {
	if idx == nil {
		return apiv3.CatalogModelFamily{}, false
	}
	for _, shape := range idx.LookupShapes(model) {
		if fam, ok := idx.MatchFamilyShape(shape); ok {
			return fam, true
		}
	}
	return apiv3.CatalogModelFamily{}, false
}

func (idx *Index) ContextWindow(model string) (WindowMatch, bool) {
	if idx == nil {
		return WindowMatch{}, false
	}
	base, sufWin, hasSuf := idx.StripWindowSuffix(model)
	if hasSuf {
		if tokens := validWindowTokens(sufWin.Tokens); tokens > 0 {
			sufWin.Tokens = tokens
			return WindowMatch{Window: sufWin, Source: WindowSourceSuffix}, true
		}
	}
	shapes := buildLookupShapes(base, idx.canonicalPrefixes)
	for _, shape := range shapes {
		if _, spec, ok := idx.ExactModel(shape); ok {
			if match, found := idx.modelSpecWindow(spec); found {
				return match, true
			}
		}
	}
	for _, shape := range shapes {
		if fam, ok := idx.MatchFamilyShape(shape); ok && fam.ContextWindow != nil {
			if tokens := validWindowTokens(fam.ContextWindow.Tokens); tokens > 0 {
				win := *fam.ContextWindow
				win.Tokens = tokens
				return WindowMatch{Window: win, Source: WindowSourceFamily}, true
			}
		}
	}
	return WindowMatch{}, false
}

func (idx *Index) modelSpecWindow(spec apiv3.CatalogModel) (WindowMatch, bool) {
	if spec.ContextWindow != nil {
		if tokens := validWindowTokens(spec.ContextWindow.Tokens); tokens > 0 {
			win := *spec.ContextWindow
			win.Tokens = tokens
			return WindowMatch{Window: win, Source: WindowSourceCatalog}, true
		}
	}
	if spec.Family != "" {
		if fam, ok := idx.familiesByID[spec.Family]; ok && fam.ContextWindow != nil {
			if tokens := validWindowTokens(fam.ContextWindow.Tokens); tokens > 0 {
				win := *fam.ContextWindow
				win.Tokens = tokens
				return WindowMatch{Window: win, Source: WindowSourceFamily}, true
			}
		}
	}
	return WindowMatch{}, false
}

func (idx *Index) DeclaredQuotaScope(model, provider string) (string, bool) {
	if idx == nil {
		return "", false
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		return "", false
	}
	shapes := idx.LookupShapes(model)
	for _, shape := range shapes {
		if _, spec, ok := idx.ExactModel(shape); ok {
			if scope, has := idx.modelSpecQuotaScope(spec, prov); has {
				return scope, true
			}
		}
	}
	for _, shape := range shapes {
		if fam, ok := idx.MatchFamilyShape(shape); ok {
			if scope, has := fam.QuotaScopes[prov]; has {
				return scope, true
			}
		}
	}
	return "", false
}

func (idx *Index) modelSpecQuotaScope(spec apiv3.CatalogModel, prov string) (string, bool) {
	if scope, has := spec.QuotaScopes[prov]; has {
		return scope, true
	}
	if spec.Family == "" {
		return "", false
	}
	fam, ok := idx.familiesByID[spec.Family]
	if !ok {
		return "", false
	}
	scope, has := fam.QuotaScopes[prov]
	return scope, has
}

func (idx *Index) QuotaScope(tool, model, provider string) string {
	if idx == nil {
		return ""
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		if spec, ok := idx.tools[idx.CanonicalTool(tool)]; ok {
			prov = spec.NativeProvider
		}
	}
	if scope, has := idx.DeclaredQuotaScope(model, prov); has {
		return scope
	}
	if spec, ok := idx.providers[prov]; ok {
		return spec.DefaultScope
	}
	return ""
}

func (idx *Index) IsRetired(tool, model string) bool {
	if idx == nil {
		return false
	}
	retired := idx.retiredByTool[idx.CanonicalTool(tool)]
	if len(retired) == 0 {
		return false
	}
	for _, shape := range idx.LookupShapes(model) {
		if retired[shape] {
			return true
		}
		if canon, ok := idx.modelByAlias[shape]; ok && retired[canon] {
			return true
		}
	}
	return false
}

func (idx *Index) DisplayName(model string) string {
	if idx == nil {
		return ""
	}
	for _, shape := range idx.LookupShapes(model) {
		if _, spec, ok := idx.ExactModel(shape); ok && strings.TrimSpace(spec.DisplayName) != "" {
			return spec.DisplayName
		}
	}
	return ""
}

func cloneContextWindow(win *apiv3.CatalogContextWindow) *apiv3.CatalogContextWindow {
	if win == nil {
		return nil
	}
	copied := *win
	return &copied
}

func normalizeScopeMap(raw map[string]string) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for prov, scope := range raw {
		normProv := strings.ToLower(strings.TrimSpace(prov))
		if normProv == "" {
			continue
		}
		out[normProv] = strings.ToLower(strings.TrimSpace(scope))
	}
	return maps.Clone(out)
}

func sortedKeys[V any](entries map[string]V) []string {
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
