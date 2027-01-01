package domain

import (
	"strings"

	"odea/shared/apiv3"
)

var effortOrder = map[string]int{"low": 1, "medium": 2, "high": 3, "xhigh": 4, "max": 5}

func (m AvailableModel) LevelID() string {
	if m.SettingsID != "" {
		return m.SettingsID
	}
	return m.ID
}

func effortVariant(tool, modelID, effort string) (AvailableModel, bool) {
	line, ok := gridLine(tool, modelID, effort)
	if !ok || line.SettingsID == "" {
		return AvailableModel{}, false
	}
	if want := NormalizeToolAlias(tool); want != "" && !strings.EqualFold(line.Tool, want) {
		return AvailableModel{}, false
	}
	return line, true
}

func EffortVariantRank(tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride) (rank int, ok bool) {
	entry, ok := effortVariant(tool, modelID, effort)
	if !ok {
		return 0, false
	}
	if lvl := HighestChosenLevel(choices, entry); lvl == MaxRank {
		return MaxRank, true
	}
	return entry.Rank, true
}

func RunsAtMax(tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride) bool {
	if rank, ok := EffortVariantRank(tool, modelID, effort, choices, legacy); ok {
		return rank == MaxRank
	}
	rank, known := EffectiveModelRank(tool, modelID, choices, legacy)
	return known && rank == MaxRank
}

func EffortRisesToMax(tool, modelID, current, next string, choices []LevelModelChoice, legacy []UserLevelOverride) bool {
	rank, ok := EffortVariantRank(tool, modelID, next, choices, legacy)
	return ok && rank == MaxRank && !RunsAtMax(tool, modelID, current, choices, legacy)
}

// The owner's per-level choices count, but never raise the session to max.
func ContinuationRank(tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride) int {
	normTool := NormalizeToolAlias(tool)
	base := 0
	if entry, ok := NamedModelEntry(normTool, modelID, effort); ok {
		if lvl := LevelOfRank(entry.Rank); lvl > 0 {
			base = lvl
		}
		if lvl := HighestChosenLevel(choices, entry); lvl > 0 && lvl < MaxRank {
			return lvl
		}
	}
	return base
}

func SuccessorRank(named int, launchLevel, tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride) int {
	if named > 0 {
		return named
	}
	if rank := RankOfLaunchLevel(launchLevel); rank > 0 {
		return rank
	}
	return ContinuationRank(tool, modelID, effort, choices, legacy)
}

type LevelFallback = apiv3.LevelFallback

func NewLevelFallback(requestedRank int, tool, modelID, effort string, choices []LevelModelChoice, legacy []UserLevelOverride, reason string) *LevelFallback {
	requested := LevelRoles[requestedRank]
	if requested == "" {
		return nil
	}
	served := NamedModelServedLevels(tool, modelID, effort, "", choices, legacy)
	if served.Computed() && served.Has(requestedRank) {
		return nil
	}
	// The obtained level is the model's base level, or "" when a legacy rank-0 row disables it.
	// The up_to range stays part of its defaults.
	obtained := ""
	if ranks := served.Ranks(); len(ranks) == 0 {
		obtained = ""
	} else if entry, ok := NamedModelEntry(tool, modelID, effort); ok {
		obtained = LevelRoles[LevelOfRank(entry.Rank)]
	}
	if obtained == requested {
		return nil
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		reason = "no model of this level is available"
	}
	return &LevelFallback{Requested: requested, Obtained: obtained, Reason: reason}
}

var unavailableReasonWords = map[string]string{
	"saturated":            "subscription saturated",
	"suspended":            "subscription suspended",
	"manual_only":          "subscription reserved for manual use",
	"unknown_filling":      "subscription whose usage is unknown",
	"unknown_availability": "local endpoint availability unknown",
	"local_unavailable":    "local endpoint unavailable",
	"local_busy":           "local endpoint busy",
	"local_full":           "local endpoint has no free slots",
	"quota_paused":         "subscription paused after a quota refusal",
	"supervised":           "supervised subscription, for no known project",
	"disabled":             "disabled in the level settings",
	"zdr_excluded":         "no zero data retention",
	"out_of_catalog":       "not offered on this machine",
}

func LevelUnavailableReason(candidates []LevelCandidate) string {
	if len(candidates) == 0 {
		return "no model is ranked at this level"
	}
	allOffCatalog := true
	for _, c := range candidates {
		if c.Reason != "out_of_catalog" {
			allOffCatalog = false
			break
		}
	}
	if allOffCatalog {
		return "no model of this level on this machine"
	}
	parts := make([]string, 0, len(candidates))
	for _, c := range candidates {
		why := unavailableReasonWords[c.Reason]
		if why == "" {
			why = "not chosen"
		}
		parts = append(parts, c.ModelID+" ("+why+")")
	}
	return strings.Join(parts, "; ")
}
