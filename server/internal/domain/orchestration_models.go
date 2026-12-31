package domain

import (
	"strings"
	"time"

	"odea/shared/modellookup"
)

func CanonicalModelID(modelID string) string {
	return ActiveModelCatalog().CanonicalModelID(modelID)
}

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

// Unlisted models follow the active catalog provider's max_guard_policy: they fail closed at MaxRank outside below_max_families, otherwise 0 (#838).
func GuardModelRank(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) int {
	return ActiveModelCatalog().GuardModelRank(tool, modelID, effort, requestedRank, choices, legacy)
}

func ModelRank(tool, modelID string) int {
	line, _ := gridLine(tool, modelID, "")
	return line.Rank
}

func LevelOfRank(rank int) int {
	if _, ok := LevelRoles[rank]; ok {
		return rank
	}
	if _, ok := LevelRoles[rank+SubLevelNotch]; ok {
		return rank + SubLevelNotch
	}
	return 0
}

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

func NormalizeToolAlias(raw string) string {
	return ActiveModelCatalog().NormalizeToolAlias(raw)
}

func ProviderOfTool(tool string) string {
	return ActiveModelCatalog().ProviderOfTool(tool)
}

// Each request goes to a free model available at call time, so a level given to it does not go stale as one given to a `:free` model does when that model leaves the free tier.
// The grid names it "free" (server/models/opencode.json): a line carries no path, and what the machine declares completes it.
const OpenRouterFreeRouter = "openrouter/openrouter/free"

func OfferModelAllowed(provider, modelID string, payer AllowancePayer, mode AccessMode) bool {
	return ActiveModelCatalog().OfferModelAllowed(provider, modelID, payer, mode)
}

func CautionFactor(provider string) float64 {
	return ActiveModelCatalog().CautionFactor(provider)
}

func BareModelID(modelID string) string {
	return modellookup.BareID(modelID)
}

func ScopesForModel(tool, modelID, provider string) []string {
	return ActiveModelCatalog().ScopesForModel(tool, modelID, provider)
}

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
