package zcode

// The model and reasoning level of a spawned conversation. The engine requires a
// level with any chosen model: session/create with a model without a level fails
// ("Reasoning level is required for account:…/GLM-5.3", observed on a spawn), and a
// model passed at creation loses its options anyway (the engine sets it again as a
// string). The holding therefore creates the session without a model, reads the
// settings returned by the creation (the engine's models, their levels, each one's
// default), then sets the model through session/setModel, object form WITH its
// level:
//   - empty request: the engine's default (defaultLevel if allowed, otherwise the
//     last of the list);
//   - requested level present in allowed: used as is;
//   - requested level absent from allowed: never escalate to a costlier level —
//     binary models (disabled/enabled) map disabled/none to disabled and any other
//     effort to enabled; other models resolve on the ordered scale
//     disabled/none < minimal < low < medium < high < xhigh < max to the highest
//     allowed level at or below the requested one, or the lowest allowed level.
// Pure functions.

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

// levelValues: the values of a list of levels ({value, label}).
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

// reasoningFallback describes a non-escalating fallback applied when a requested
// reasoning level is not offered by the model.
type reasoningFallback struct {
	Requested string
	Chosen    string
	Allowed   []string
	Reason    string
}

// effortRank orders known reasoning levels from least to most expensive.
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

// lowestAllowedLevel returns the allowed level with the lowest known rank on the
// ordered effort scale, or the first listed level when none has a known rank.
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

// chooseReasoningLevel picks the reasoning level to send to ZCode for a model
// advertising allowed levels and an optional engine defaultLevel.
//
// An empty request keeps the engine default (defaultLevel if allowed, otherwise
// the last element of allowed) without reporting a fallback. An allowed request
// is returned verbatim without a fallback. An unlisted request never escalates to
// a costlier level and returns a non-nil reasoningFallback describing the choice.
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

// modelMatchTier scores how a requested identifier matches an engine one:
// 3 exact, 2 case-insensitive, 1 dot/dash-normalized case-insensitive
// ("glm-5-3" and "glm-5.3" both name the engine's "GLM-5.3"), 0 no match.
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

// modelSelection: the selection to set through session/setModel for the requested
// model ("providerId/modelId", split at the first "/"; without "/": the only engine
// model with that name), according to the settings returned by session/create. The
// requested identifiers are matched tolerantly (trimmed, then exact, case-insensitive,
// dot/dash-normalized — "glm-5.3", "glm-5-3", "provider/glm-5.3" all resolve), the
// best-scoring match wins, and the engine's canonical ref is sent back.
// Error: model absent from the settings, or ambiguous name.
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

// levelOnly: without a requested model, the level to set through
// session/setThoughtLevel — resolved with the same non-escalating fallback as
// modelSelection; "": nothing to set (empty request, no available levels, or the
// resolved level already equals the current one).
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
