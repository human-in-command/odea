package zcode

// The engine requires a reasoning level with any model: session/create without one
// fails, and a model passed at creation loses its options. So the model is set after
// creation (session/setModel, with its level); an unlisted level never escalates.

import (
	"fmt"
	"strings"
)

type reasoningLevelOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type modelRef struct {
	ProviderID string `json:"providerId"`
	ModelID    string `json:"modelId"`
}

type availableModel struct {
	Ref       modelRef `json:"ref"`
	Label     string   `json:"label"`
	Reasoning struct {
		Levels       []reasoningLevelOption `json:"levels"`
		DefaultLevel string                 `json:"defaultLevel"`
	} `json:"reasoning"`
}

type engineSettings struct {
	Model struct {
		Current   *modelSelectionPayload `json:"current,omitempty"`
		Available []availableModel       `json:"available"`
	} `json:"model"`
	ThoughtLevel struct {
		Enabled      bool                   `json:"enabled"`
		Current      string                 `json:"current"`
		DefaultLevel string                 `json:"defaultLevel"`
		Available    []reasoningLevelOption `json:"available"`
	} `json:"thoughtLevel"`
}

type modelSelectionPayload struct {
	ProviderID string                 `json:"providerId"`
	ModelID    string                 `json:"modelId"`
	Options    *modelSelectionOptions `json:"options,omitempty"`
}

type modelSelectionOptions struct {
	ReasoningLevel string `json:"reasoningLevel"`
}

func levelValues(levels []reasoningLevelOption) []string {
	var out []string
	for _, n := range levels {
		if n.Value != "" {
			out = append(out, n.Value)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

type reasoningFallback struct {
	Requested string
	Chosen    string
	Allowed   []string
	Reason    string
}

func effortRank(level string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "disabled", "none":
		return 0, true
	case "minimal":
		return 1, true
	case "low":
		return 2, true
	case "medium":
		return 3, true
	case "high":
		return 4, true
	case "xhigh":
		return 5, true
	case "max":
		return 6, true
	default:
		return 0, false
	}
}

func isBinaryLevels(allowed []string) bool {
	return len(allowed) == 2 && contains(allowed, "disabled") && contains(allowed, "enabled")
}

func lowestAllowedLevel(allowed []string) string {
	best := ""
	bestRank := 0
	hasRanked := false
	for _, lvl := range allowed {
		rank, ok := effortRank(lvl)
		if !ok {
			continue
		}
		if !hasRanked || rank < bestRank {
			best = lvl
			bestRank = rank
			hasRanked = true
		}
	}
	if hasRanked {
		return best
	}
	return allowed[0]
}

func chooseReasoningLevel(allowed []string, defaultLevel, requested string) (string, *reasoningFallback) {
	if len(allowed) == 0 {
		return "", nil
	}
	if requested == "" {
		if contains(allowed, defaultLevel) {
			return defaultLevel, nil
		}
		return allowed[len(allowed)-1], nil
	}
	if contains(allowed, requested) {
		return requested, nil
	}
	if isBinaryLevels(allowed) {
		chosen := "enabled"
		norm := strings.ToLower(strings.TrimSpace(requested))
		if norm == "disabled" || norm == "none" {
			chosen = "disabled"
		}
		return chosen, &reasoningFallback{
			Requested: requested,
			Chosen:    chosen,
			Allowed:   allowed,
			Reason:    "binary reasoning model (disabled/enabled)",
		}
	}
	reqRank, ok := effortRank(requested)
	if !ok {
		chosen := lowestAllowedLevel(allowed)
		return chosen, &reasoningFallback{
			Requested: requested,
			Chosen:    chosen,
			Allowed:   allowed,
			Reason:    "unrecognized requested level; using lowest allowed",
		}
	}
	best := ""
	bestRank := -1
	for _, lvl := range allowed {
		rank, ranked := effortRank(lvl)
		if ranked && rank <= reqRank && rank > bestRank {
			best = lvl
			bestRank = rank
		}
	}
	if best != "" {
		return best, &reasoningFallback{
			Requested: requested,
			Chosen:    best,
			Allowed:   allowed,
			Reason:    "highest allowed level at or below requested",
		}
	}
	chosen := lowestAllowedLevel(allowed)
	return chosen, &reasoningFallback{
		Requested: requested,
		Chosen:    chosen,
		Allowed:   allowed,
		Reason:    "no allowed level at or below requested; using lowest allowed",
	}
}

func modelMatchTier(requested, candidate string) int {
	if requested == "" || candidate == "" {
		return 0
	}
	if requested == candidate {
		return 3
	}
	if strings.EqualFold(requested, candidate) {
		return 2
	}
	if normalizeModelID(requested) == normalizeModelID(candidate) {
		return 1
	}
	return 0
}

func normalizeModelID(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), ".", "-")
}

// Sends the engine's canonical ref back, never the requested spelling.
func modelSelection(settings engineSettings, model, reasoning string) (modelSelectionPayload, *reasoningFallback, error) {
	model = strings.TrimSpace(model)
	pid, mid, withProvider := strings.Cut(model, "/")
	pid, mid = strings.TrimSpace(pid), strings.TrimSpace(mid)
	if !withProvider {
		pid, mid = "", model
	}
	bestScore := 0
	var foundSet []availableModel
	for _, e := range settings.Model.Available {
		modelTier := modelMatchTier(mid, e.Ref.ModelID)
		if modelTier == 0 {
			continue
		}
		providerTier := 0
		if withProvider && pid != "" {
			providerTier = modelMatchTier(pid, e.Ref.ProviderID)
			if providerTier == 0 {
				continue
			}
		}
		score := modelTier*4 + providerTier
		if score > bestScore {
			bestScore = score
			foundSet = []availableModel{e}
		} else if score == bestScore {
			foundSet = append(foundSet, e)
		}
	}
	switch {
	case len(foundSet) == 0:
		return modelSelectionPayload{}, nil, fmt.Errorf("model %s not found in engine", model)
	case len(foundSet) > 1:
		return modelSelectionPayload{}, nil, fmt.Errorf("model %s ambiguous: served by multiple providers", model)
	}
	chosen := foundSet[0]
	sel := modelSelectionPayload{ProviderID: chosen.Ref.ProviderID, ModelID: chosen.Ref.ModelID}
	allowed := levelValues(chosen.Reasoning.Levels)
	if len(allowed) == 0 {
		return sel, nil, nil
	}
	level, fb := chooseReasoningLevel(allowed, chosen.Reasoning.DefaultLevel, reasoning)
	sel.Options = &modelSelectionOptions{ReasoningLevel: level}
	return sel, fb, nil
}

func levelOnly(settings engineSettings, reasoning string) (string, *reasoningFallback) {
	if reasoning == "" {
		return "", nil
	}
	t := settings.ThoughtLevel
	allowed := levelValues(t.Available)
	if len(allowed) == 0 {
		return "", nil
	}
	chosen, fb := chooseReasoningLevel(allowed, t.DefaultLevel, reasoning)
	if chosen == "" || chosen == t.Current {
		return "", fb
	}
	return chosen, fb
}
