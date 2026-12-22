package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultQuotaReadInterval is the polling cadence used when a provider is
	// unknown to the catalog or does not declare a custom cadence.
	DefaultQuotaReadInterval = 15 * time.Minute
	// DefaultQuotaFastReadInterval is the accelerated polling cadence used for
	// unknown providers once their 5h usage crosses QuotaReadFastThreshold5h.
	DefaultQuotaFastReadInterval = 5 * time.Minute
	// QuotaReadFastThreshold5h is the 5h utilization percentage at which
	// providers with a declared fast interval switch to it.
	QuotaReadFastThreshold5h = 60.0
)

// Pure lookup methods over an immutable ModelCatalog snapshot.

// Provider returns the ProviderSpec for provider (case-insensitive).
func (c *ModelCatalog) Provider(name string) (ProviderSpec, bool) {
	if c == nil {
		return ProviderSpec{}, false
	}
	spec, ok := c.Providers[strings.ToLower(strings.TrimSpace(name))]
	return spec, ok
}

// KnownProvider reports whether provider exists in the active catalog.
func (c *ModelCatalog) KnownProvider(name string) bool {
	_, ok := c.Provider(name)
	return ok
}

// ProviderDisplayName returns the catalog display name for provider, falling back
// to title-casing the first rune for unknown providers.
func (c *ModelCatalog) ProviderDisplayName(provider string) string {
	trimmed := strings.TrimSpace(provider)
	if trimmed == "" {
		return ""
	}
	if p, ok := c.Provider(trimmed); ok && p.DisplayName != "" {
		return p.DisplayName
	}
	first, size := utf8.DecodeRuneInString(trimmed)
	return strings.ToUpper(string(first)) + trimmed[size:]
}

// ProviderDisplayName returns the catalog display name for provider using the
// active catalog snapshot.
func ProviderDisplayName(provider string) string {
	return ActiveModelCatalog().ProviderDisplayName(provider)
}

// QuotaReadInterval returns the polling cadence for provider given its latest
// 5h utilization percentage, using the provider's declared catalog intervals.
// Absent quota_read_fast_interval_s disables acceleration; an unknown provider
// falls back to 15m (5m at >= 60% 5h usage).
func (c *ModelCatalog) QuotaReadInterval(provider string, usage5h *float64) time.Duration {
	p, ok := c.Provider(provider)
	if !ok || p.QuotaReadIntervalS == 0 {
		if usage5h != nil && *usage5h >= QuotaReadFastThreshold5h {
			return DefaultQuotaFastReadInterval
		}
		return DefaultQuotaReadInterval
	}
	if p.QuotaReadFastIntervalS > 0 && usage5h != nil && *usage5h >= QuotaReadFastThreshold5h {
		return time.Duration(p.QuotaReadFastIntervalS) * time.Second
	}
	return time.Duration(p.QuotaReadIntervalS) * time.Second
}

// QuotaReadInterval returns the polling cadence for provider from the active catalog.
func QuotaReadInterval(provider string, usage5h *float64) time.Duration {
	return ActiveModelCatalog().QuotaReadInterval(provider, usage5h)
}

// CautionFactor returns the quota caution multiplier configured for provider,
// defaulting to DefaultCaution when unset.
func (c *ModelCatalog) CautionFactor(provider string) float64 {
	if p, ok := c.Provider(provider); ok && p.CautionFactor > 0 {
		return p.CautionFactor
	}
	return DefaultCaution
}

// PrimaryQuotaWindow returns the primary quota window metadata for provider,
// or false when the provider has no measurable primary quota window.
func (c *ModelCatalog) PrimaryQuotaWindow(provider string) (CatalogQuotaWindow, bool) {
	p, ok := c.Provider(provider)
	if !ok || p.PrimaryQuotaWindow == nil {
		return CatalogQuotaWindow{}, false
	}
	return *p.PrimaryQuotaWindow, true
}

// NormalizeToolAlias maps a tool name or alias to its canonical tool identifier.
func (c *ModelCatalog) NormalizeToolAlias(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || c == nil {
		return trimmed
	}
	if canonical, ok := c.toolAliases[strings.ToLower(trimmed)]; ok {
		return canonical
	}
	return trimmed
}

// Tool returns the ToolSpec for a canonical tool name or alias.
func (c *ModelCatalog) Tool(name string) (ToolSpec, bool) {
	if c == nil {
		return ToolSpec{}, false
	}
	norm := strings.ToLower(c.NormalizeToolAlias(name))
	spec, ok := c.Tools[norm]
	return spec, ok
}

// ToolAliases returns the canonical tool key and every declared alias in
// deterministic lowercase order, always starting with the normalized input.
func (c *ModelCatalog) ToolAliases(tool string) []string {
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "" {
		return nil
	}
	out := []string{t}
	seen := map[string]bool{t: true}
	if c == nil {
		return out
	}
	canon := strings.ToLower(c.NormalizeToolAlias(t))
	if canon != "" && !seen[canon] {
		seen[canon] = true
		out = append(out, canon)
	}
	if spec, ok := c.Tools[canon]; ok {
		for _, raw := range spec.Aliases {
			a := strings.ToLower(strings.TrimSpace(raw))
			if a != "" && !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// ToolAliases returns all lookup keys for tool from the active catalog.
func ToolAliases(tool string) []string {
	return ActiveModelCatalog().ToolAliases(tool)
}

// ToolEngine returns the usage-screen engine slug for tool, returning "?" for
// blank input and the lowercased input when the tool is unknown.
func (c *ModelCatalog) ToolEngine(tool string) string {
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "" {
		return "?"
	}
	if spec, ok := c.Tool(t); ok && spec.Engine != "" {
		return spec.Engine
	}
	return t
}

// ToolEngine returns the usage-screen engine slug for tool from the active catalog.
func ToolEngine(tool string) string {
	return ActiveModelCatalog().ToolEngine(tool)
}

// ToolFamily returns the family slug for tool, falling back to the lowercased
// input when the tool is unknown.
func (c *ModelCatalog) ToolFamily(tool string) string {
	t := strings.ToLower(strings.TrimSpace(tool))
	if t == "" {
		return ""
	}
	if spec, ok := c.Tool(t); ok && spec.Family != "" {
		return spec.Family
	}
	return t
}

// ToolFamily returns the family slug for tool from the active catalog.
func ToolFamily(tool string) string {
	return ActiveModelCatalog().ToolFamily(tool)
}

// ToolAgentSlug returns the declared derived-agent slug for tool, falling back
// to the lowercased trimmed input when absent or unknown.
func (c *ModelCatalog) ToolAgentSlug(tool string) string {
	trimmed := strings.ToLower(strings.TrimSpace(tool))
	if trimmed == "" {
		return ""
	}
	if spec, ok := c.Tool(trimmed); ok && spec.AgentSlug != nil && *spec.AgentSlug != "" {
		return *spec.AgentSlug
	}
	return trimmed
}

// ToolAgentSlug returns the declared derived-agent slug for tool from the active catalog.
func ToolAgentSlug(tool string) string {
	return ActiveModelCatalog().ToolAgentSlug(tool)
}

// ToolMetricNature returns the default context metric nature declared for tool,
// defaulting to MetricNatureFill when unknown.
func (c *ModelCatalog) ToolMetricNature(tool string) MetricNature {
	if spec, ok := c.Tool(tool); ok && spec.DefaultMetricNature.Valid() {
		return spec.DefaultMetricNature
	}
	return MetricNatureFill
}

// NormalizeMetricNature maps a raw metric nature string or falls back to the
// tool's declared default_metric_nature from the active catalog.
func NormalizeMetricNature(raw, agentType string) MetricNature {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fill", "remplissage":
		return MetricNatureFill
	case "cumulative", "cumul":
		return MetricNatureCumulative
	default:
		return ActiveModelCatalog().ToolMetricNature(agentType)
	}
}

// ProviderOfTool returns the native provider slug of tool (alias-aware).
func (c *ModelCatalog) ProviderOfTool(tool string) string {
	if t, ok := c.Tool(tool); ok {
		return t.NativeProvider
	}
	return ""
}

// ToolDisplayName returns the human-readable name for tool, falling back to
// the trimmed input or "the tool" when blank.
func (c *ModelCatalog) ToolDisplayName(tool string) string {
	if t, ok := c.Tool(tool); ok && t.DisplayName != "" {
		return t.DisplayName
	}
	if trimmed := strings.TrimSpace(tool); trimmed != "" {
		return trimmed
	}
	return "the tool"
}

// ToolSupportsIsolation reports whether tool supports worktree spawn isolation.
func (c *ModelCatalog) ToolSupportsIsolation(tool string) bool {
	t, ok := c.Tool(tool)
	return ok && t.SupportsWorktreeIsolation
}

// ToolAcceptsReasoning reports whether reasoning is accepted by tool.
func (c *ModelCatalog) ToolAcceptsReasoning(tool, reasoning string) bool {
	r := strings.TrimSpace(reasoning)
	if r == "" {
		return true
	}
	if !isValidReasoningToken(r) {
		return false
	}
	t, ok := c.Tool(tool)
	if !ok {
		return false
	}
	if t.AcceptsAnyEffort {
		return true
	}
	return slices.Contains(t.AcceptedEfforts, strings.ToLower(r))
}

func isValidReasoningToken(r string) bool {
	if len(r) == 0 || len(r) > 40 {
		return false
	}
	for i := 0; i < len(r); i++ {
		ch := r[i]
		isAlnum := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if isAlnum || ch == '_' || (i > 0 && ch == '-') {
			continue
		}
		return false
	}
	return true
}

// AllowedReconnectHosts returns a copy of the allowed HTTPS reconnect hostnames
// for tool, or nil if the tool does not support interactive reconnect.
func (c *ModelCatalog) AllowedReconnectHosts(tool string) []string {
	t, ok := c.Tool(tool)
	if !ok || len(t.ReconnectHosts) == 0 {
		return nil
	}
	return append([]string(nil), t.ReconnectHosts...)
}

// DefaultToolOrder returns the ordered list of multi-provider tools from
// lightest to heaviest when a subscription has no preferred tool.
func (c *ModelCatalog) DefaultToolOrder() []string {
	if c == nil || len(c.defaultToolOrder) == 0 {
		return nil
	}
	return append([]string(nil), c.defaultToolOrder...)
}

// CanonicalModelID strips wrapper paths, vendor prefixes configured in the
// catalog, and colon-delimited version suffixes, returning lowercase.
func (c *ModelCatalog) CanonicalModelID(modelID string) string {
	s := BareModelID(modelID)
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	if c == nil {
		return s
	}
	for _, prefix := range c.CanonicalPrefixes {
		if i := strings.Index(s, prefix); i > 0 {
			s = s[i:]
			break
		}
	}
	return s
}

// Model looks up a concrete model by canonical ID or alias (case-insensitive).
func (c *ModelCatalog) Model(modelID string) (string, ModelSpec, bool) {
	if c == nil {
		return "", ModelSpec{}, false
	}
	key := strings.ToLower(strings.TrimSpace(modelID))
	if key == "" {
		return "", ModelSpec{}, false
	}
	if canonical, ok := c.modelAliases[key]; ok {
		if spec, exists := c.Models[canonical]; exists {
			return canonical, spec, true
		}
	}
	return "", ModelSpec{}, false
}

// MatchFamily returns the first non-disabled ModelFamilySpec whose prefix
// matches the normalized bare model identifier without hitting any exclusion.
func (c *ModelCatalog) MatchFamily(modelID string) (ModelFamilySpec, bool) {
	if c == nil {
		return ModelFamilySpec{}, false
	}
	bare := BareModelID(modelID)
	if bare == "" {
		return ModelFamilySpec{}, false
	}
	for _, fam := range c.Families {
		if !strings.HasPrefix(bare, fam.Prefix) {
			continue
		}
		excluded := false
		for _, sub := range fam.ExcludeSubstrings {
			if strings.Contains(bare, sub) {
				excluded = true
				break
			}
		}
		if !excluded {
			return fam, true
		}
	}
	return ModelFamilySpec{}, false
}

// OfferModelAllowed reports whether modelID may be offered on provider according
// to the provider's configured offer_policy.
func (c *ModelCatalog) OfferModelAllowed(provider, modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if m == "" {
		return false
	}
	provKey := strings.ToLower(strings.TrimSpace(provider))
	p, ok := c.Provider(provKey)
	if !ok || p.OfferPolicy == nil {
		return true
	}
	pol := p.OfferPolicy
	switch pol.Mode {
	case OfferPolicyAny:
		return true
	case OfferPolicyFreeSuffixOrRouter:
		if pol.RequiredPrefix != "" && !strings.HasPrefix(m, pol.RequiredPrefix) {
			return false
		}
		return (pol.FreeSuffix != "" && strings.HasSuffix(m, pol.FreeSuffix)) ||
			(pol.FreeRouter != "" && m == pol.FreeRouter)
	case OfferPolicyWhitelist:
		return c.offerWhitelistSet[provKey][m]
	case OfferPolicyRequireProviderPrefix:
		return pol.RequiredPrefix != "" && strings.HasPrefix(m, pol.RequiredPrefix) && len(m) > len(pol.RequiredPrefix)
	case OfferPolicyRequireEndpointPrefix:
		i := strings.IndexByte(m, '/')
		return i > 0 && !strings.HasSuffix(m, "/")
	default:
		return true
	}
}

// ScopesForModel returns the quota scopes applicable to (tool, modelID, provider)
// ordered from account-wide ("") to model/family scope.
func (c *ModelCatalog) ScopesForModel(tool, modelID, provider string) []string {
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		prov = c.ProviderOfTool(tool)
	}
	bare := BareModelID(modelID)
	if _, spec, ok := c.Model(bare); ok {
		if scope, has := spec.QuotaScopes[prov]; has {
			if scope == "" {
				return []string{""}
			}
			return []string{"", scope}
		}
	}
	if fam, ok := c.MatchFamily(bare); ok {
		if scope, has := fam.QuotaScopes[prov]; has {
			if scope == "" {
				return []string{""}
			}
			return []string{"", scope}
		}
	}
	if p, ok := c.Provider(prov); ok && p.DefaultScope != "" {
		return []string{"", p.DefaultScope}
	}
	return []string{""}
}

// GuardModelRank returns the rank the max-tier guardrail assumes for a launch's
// final model at the requested level, using the active catalog's provider
// fail-closed policy when the model is not ranked by choices or the grid.
func (c *ModelCatalog) GuardModelRank(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) int {
	if strings.TrimSpace(modelID) == "" {
		return 0
	}
	if entry, ok := NamedModelEntry(tool, modelID, effort); ok {
		eff := ApplyLevelChoices([]AvailableModel{entry}, choices, legacy)
		if len(eff) > 0 {
			return MaxGuardRank(eff[0], requestedRank)
		}
	}
	if r, ok := EffectiveModelRank(tool, modelID, choices, legacy); ok {
		return MaxGuardRank(AvailableModel{ID: modelID, Rank: r, Tool: c.NormalizeToolAlias(tool)}, requestedRank)
	}
	if c == nil {
		return 0
	}
	raw := strings.ToLower(modelID)
	canon := c.CanonicalModelID(modelID)
	for _, provKey := range sortedMapKeys(c.Providers) {
		p := c.Providers[provKey]
		if p.MaxGuardPolicy != MaxGuardFailClosed {
			continue
		}
		if matched, rank := matchFailClosedGuardProvider(p, raw, canon); matched {
			return rank
		}
	}
	return 0
}

func matchFailClosedGuardProvider(p ProviderSpec, rawLower, canon string) (bool, int) {
	name := canon
	matchedProvider := false
	for _, rawTok := range p.MaxGuardVendorTokens {
		tok := strings.ToLower(strings.TrimSpace(rawTok))
		if tok == "" {
			continue
		}
		if i := strings.LastIndex(name, tok+"."); i >= 0 {
			name = name[i+len(tok)+1:]
		}
		if strings.Contains(rawLower, tok) {
			matchedProvider = true
		}
	}
	if !matchedProvider {
		for _, rawPrefix := range p.MaxGuardPrefixes {
			prefix := strings.ToLower(strings.TrimSpace(rawPrefix))
			if prefix != "" && strings.HasPrefix(name, prefix) {
				matchedProvider = true
				break
			}
		}
	}
	if !matchedProvider {
		return false, 0
	}
	for _, rawFam := range p.BelowMaxFamilies {
		fam := strings.ToLower(strings.TrimSpace(rawFam))
		if fam != "" && strings.HasPrefix(name, fam) {
			return true, 0
		}
	}
	return true, MaxRank
}
