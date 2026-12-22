package httpx

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const catalogCacheControl = "private, no-cache"

// BuildCatalogResponse projects an immutable domain.ModelCatalog into the
// read-only wire DTO shared by UI and connector endpoints, omitting
// server-internal policies and billing/pricing fields.
func BuildCatalogResponse(cat *domain.ModelCatalog) apiv3.ModelCatalogResponse {
	if cat == nil {
		return apiv3.ModelCatalogResponse{
			WindowSuffixes: map[string]apiv3.CatalogContextWindow{},
			Providers:      map[string]apiv3.CatalogProvider{},
			Tools:          map[string]apiv3.CatalogTool{},
			Families:       []apiv3.CatalogModelFamily{},
			Models:         map[string]apiv3.CatalogModel{},
		}
	}

	windowSuffixes := make(map[string]apiv3.CatalogContextWindow, len(cat.WindowSuffixes))
	for k, cw := range cat.WindowSuffixes {
		windowSuffixes[k] = projectContextWindow(cw)
	}

	providers := make(map[string]apiv3.CatalogProvider, len(cat.Providers))
	for k, p := range cat.Providers {
		providers[k] = projectProvider(p)
	}

	tools := make(map[string]apiv3.CatalogTool, len(cat.Tools))
	for k, t := range cat.Tools {
		tools[k] = projectTool(t)
	}

	families := make([]apiv3.CatalogModelFamily, 0, len(cat.Families))
	for _, fam := range cat.Families {
		families = append(families, projectFamily(fam))
	}

	models := make(map[string]apiv3.CatalogModel, len(cat.Models))
	for k, m := range cat.Models {
		models[k] = projectModel(m)
	}

	return apiv3.ModelCatalogResponse{
		Version:        cat.Version,
		WindowSuffixes: windowSuffixes,
		Providers:      providers,
		Tools:          tools,
		Families:       families,
		Models:         models,
	}
}

// CatalogETag returns the strong quoted ETag for cat, or "" when unavailable.
func CatalogETag(cat *domain.ModelCatalog) string {
	if cat == nil || cat.Version == "" {
		return ""
	}
	return fmt.Sprintf("%q", cat.Version)
}

// ETagMatches reports whether an HTTP If-None-Match header value matches etag
// under RFC 9110 weak comparison (supporting strong "...", weak W/"...",
// comma-separated lists, and "*").
func ETagMatches(ifNoneMatch, etag string) bool {
	if etag == "" {
		return false
	}
	header := strings.TrimSpace(ifNoneMatch)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	target := strings.TrimPrefix(etag, "W/")
	for len(header) > 0 {
		token, rest := nextETagToken(header)
		if token != "" && strings.TrimPrefix(token, "W/") == target {
			return true
		}
		header = rest
	}
	return false
}

// nextETagToken extracts the next comma-separated entity-tag token without
// splitting inside quotes.
func nextETagToken(s string) (string, string) {
	s = strings.TrimSpace(s)
	inQuotes := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if ch == ',' && !inQuotes {
			return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

// WriteCatalogResponse writes either 304 Not Modified (when If-None-Match
// matches the active catalog ETag) or 200 OK with the projected catalog DTO.
func WriteCatalogResponse(w http.ResponseWriter, r *http.Request, cat *domain.ModelCatalog) {
	etag := CatalogETag(cat)
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.Header().Set("Cache-Control", catalogCacheControl)
	if ETagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	WriteJSON(w, http.StatusOK, BuildCatalogResponse(cat))
}

func projectContextWindow(cw domain.ContextWindowSpec) apiv3.CatalogContextWindow {
	return apiv3.CatalogContextWindow{
		Tokens:      cw.Tokens,
		Reliability: apiv3.CatalogReliability(cw.Reliability),
		Source:      cw.Source,
	}
}

func projectContextWindowPtr(cw *domain.ContextWindowSpec) *apiv3.CatalogContextWindow {
	if cw == nil {
		return nil
	}
	out := projectContextWindow(*cw)
	return &out
}

func projectProvider(p domain.ProviderSpec) apiv3.CatalogProvider {
	out := apiv3.CatalogProvider{
		DisplayName:  p.DisplayName,
		ScopeOrder:   slices.Clone(p.ScopeOrder),
		DefaultScope: p.DefaultScope,
	}
	if p.OfferPolicy != nil {
		out.OfferPolicy = &apiv3.CatalogOfferPolicy{
			Mode:           apiv3.OfferPolicyMode(p.OfferPolicy.Mode),
			RequiredPrefix: p.OfferPolicy.RequiredPrefix,
			FreeSuffix:     p.OfferPolicy.FreeSuffix,
			FreeRouter:     p.OfferPolicy.FreeRouter,
			Whitelist:      slices.Clone(p.OfferPolicy.Whitelist),
		}
	}
	return out
}

func projectTool(t domain.ToolSpec) apiv3.CatalogTool {
	var efforts []apiv3.EffortLevel
	if len(t.AcceptedEfforts) > 0 {
		efforts = make([]apiv3.EffortLevel, len(t.AcceptedEfforts))
		for i, eff := range t.AcceptedEfforts {
			efforts[i] = apiv3.EffortLevel(eff)
		}
	}
	return apiv3.CatalogTool{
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
		DefaultMetricNature:       apiv3.MetricNature(t.DefaultMetricNature),
		SupportsWorktreeIsolation: t.SupportsWorktreeIsolation,
		AcceptedEfforts:           efforts,
		AcceptsAnyEffort:          t.AcceptsAnyEffort,
		FallbackModels:            slices.Clone(t.FallbackModels),
		DefaultModel:              t.DefaultModel,
		PromptCache:               projectPromptCache(t.PromptCache),
	}
}

func projectPromptCache(p *domain.PromptCacheSpec) *apiv3.CatalogPromptCache {
	if p == nil {
		return nil
	}
	var choices []apiv3.PromptCacheChoice
	for _, c := range p.Choices {
		choices = append(choices, apiv3.PromptCacheChoice(c))
	}
	return &apiv3.CatalogPromptCache{
		SetBy:           apiv3.PromptCacheSetter(p.SetBy),
		Choices:         choices,
		LifetimeMinutes: p.LifetimeMinutes,
		Source:          p.Source,
	}
}

func projectFamily(f domain.ModelFamilySpec) apiv3.CatalogModelFamily {
	return apiv3.CatalogModelFamily{
		ID:                f.ID,
		Prefix:            f.Prefix,
		ExcludeSubstrings: slices.Clone(f.ExcludeSubstrings),
		Provider:          f.Provider,
		QuotaScopes:       maps.Clone(f.QuotaScopes),
		ContextWindow:     projectContextWindowPtr(f.ContextWindow),
	}
}

func projectModel(m domain.ModelSpec) apiv3.CatalogModel {
	return apiv3.CatalogModel{
		Provider:       m.Provider,
		Family:         m.Family,
		DisplayName:    m.DisplayName,
		Aliases:        slices.Clone(m.Aliases),
		QuotaScopes:    maps.Clone(m.QuotaScopes),
		RetiredInTools: slices.Clone(m.RetiredInTools),
		ContextWindow:  projectContextWindowPtr(m.ContextWindow),
	}
}
