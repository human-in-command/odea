package domain

import (
	"strings"
	"time"
)

// Model identity, ranking and provider rules.

// CanonicalModelID strips what wraps a model family name so ranking sees the
// model itself: an account or provider path ("account:zai-plan/GLM-5.3"), a
// vendor prefix configured in the catalog ("us.anthropic.claude-...") and a
// version suffix after ':' ("...-v1:0"). Lowercase; "" for a blank id.
func CanonicalModelID(modelID string) string {
	return ActiveModelCatalog().CanonicalModelID(modelID)
}

// EffectiveModelRank returns the rank of (tool, modelID) for its owner: the
// highest level a per-level choice names it for, else the grid. Legacy rank-0
// rows do not lower the model. known is false when neither ranks it.
func EffectiveModelRank(tool, modelID string, choices []LevelModelChoice, legacy []UserLevelOverride) (rank int, known bool) {
	if strings.TrimSpace(modelID) == "" {
		return 0, false
	}
	ids := []string{modelID, CanonicalModelID(modelID)}
	normTool := NormalizeToolAlias(tool)
	for _, id := range ids {
		for _, c := range choices {
			if c.ModelID == "" || c.LevelRank <= rank {
				continue
			}
			if strings.EqualFold(NormalizeToolAlias(c.Tool), normTool) &&
				(strings.EqualFold(strings.TrimSpace(c.ModelID), strings.TrimSpace(id)) ||
					BareModelID(c.ModelID) == BareModelID(id)) {
				rank = c.LevelRank
				known = true
			}
		}
	}
	if known {
		return rank, true
	}
	for _, id := range ids {
		if r := ModelRank(tool, id); r > 0 {
			return r, true
		}
	}
	return 0, false
}

// GuardModelRank is the rank the max-tier guardrail assumes for a launch's
// final model at the requested level (#838): MaxGuardRank of the model's catalog
// entry under the owner's per-level choices — the catalog rank always counts,
// and a choice for level max counts as max when max is requested. Unlisted
// models follow the active catalog provider's max_guard_policy (fail-closed at
// MaxRank outside below_max_families, or 0 otherwise).
func GuardModelRank(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) int {
	return ActiveModelCatalog().GuardModelRank(tool, modelID, effort, requestedRank, choices, legacy)
}

// ModelRank returns the rank the grid gives a model, 0 when no line matches it.
func ModelRank(tool, modelID string) int {
	line, _ := gridLine(tool, modelID, "")
	return line.Rank
}

// LevelOfRank returns the arbitration level a catalog rank serves: itself for
// an exact level, the level right above it for a sub-level notch (rank+1), or
// 0 if the rank is outside automatic arbitration.
func LevelOfRank(rank int) int {
	if _, ok := LevelRoles[rank]; ok {
		return rank
	}
	if _, ok := LevelRoles[rank+SubLevelNotch]; ok {
		return rank + SubLevelNotch
	}
	return 0
}

// ResolveSessionLevel returns the canonical Odea cognitive tier slug
// ("basic", "standard", "advanced", "expert", "max") for a session's tool,
// concrete model ID, and optional reasoning effort, honoring the owner's
// per-level choices first and falling back to the grid. Returns "" when the
// model is unknown or disabled by a legacy rank-0 row no choice lifts.
func ResolveSessionLevel(tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride) string {
	normTool := NormalizeToolAlias(tool)
	if NamedModelDisabled(normTool, modelID, effort, "", choices, legacy) {
		return ""
	}
	entry, ok := NamedModelEntry(normTool, modelID, effort)
	if !ok {
		return ""
	}
	if lvl := HighestChosenLevel(choices, entry); lvl > 0 {
		return LevelRoles[lvl]
	}
	return LevelRoles[LevelOfRank(entry.Rank)]
}

// NormalizeToolAlias maps common CLI tool aliases to their canonical Odea tool name.
func NormalizeToolAlias(raw string) string {
	return ActiveModelCatalog().NormalizeToolAlias(raw)
}

// ProviderOfTool resolves the provider name for a known CLI tool.
func ProviderOfTool(tool string) string {
	return ActiveModelCatalog().ProviderOfTool(tool)
}

// OpenRouterFreeRouter is OpenRouter's Free Models Router: each request goes to a
// free model available at call time, so a level given to it does not go stale as
// one given to a `:free` model does when that model leaves the free tier. The
// grid names it "free" (server/models/opencode.json): a line carries no path,
// and what the machine declares completes it.
const OpenRouterFreeRouter = "openrouter/openrouter/free"

// OfferModelAllowed reports whether a machine-offered model identifier may be
// selected for a provider according to its catalog offer_policy.
func OfferModelAllowed(provider, modelID string) bool {
	return ActiveModelCatalog().OfferModelAllowed(provider, modelID)
}

// CautionFactor returns the provider caution multiplier tied to quota polling cadence.
func CautionFactor(provider string) float64 {
	return ActiveModelCatalog().CautionFactor(provider)
}

// BareModelID normalizes a model identifier to lowercase and strips any
// leading provider or account prefix before the last slash (e.g.
// "account:zai-plan/GLM-5.3" -> "glm-5.3").
func BareModelID(modelID string) string {
	s := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return s
}

// ScopesForModel returns the quota scopes applicable to a (tool, model, provider)
// tuple, ordered from account-wide ("") to model-family scope.
func ScopesForModel(tool, modelID, provider string) []string {
	return ActiveModelCatalog().ScopesForModel(tool, modelID, provider)
}

// ClassifyInFlightSession classifies an open session as "active", "idle", or "dormant".
func ClassifyInFlightSession(inTurn bool, activityState string, startedAt, lastMessageAt *time.Time, now time.Time) string {
	if inTurn || strings.EqualFold(strings.TrimSpace(activityState), "working") || strings.EqualFold(strings.TrimSpace(activityState), "travaille") {
		return "active"
	}
	if now.IsZero() {
		return "dormant"
	}
	if startedAt != nil {
		age := now.Sub(*startedAt)
		if age >= 0 && age <= ActiveBirthWindow {
			return "active"
		}
	}
	for _, ts := range []*time.Time{lastMessageAt, startedAt} {
		if ts != nil {
			age := now.Sub(*ts)
			if age >= 0 && age <= WarmSessionWindow {
				return "idle"
			}
		}
	}
	return "dormant"
}
