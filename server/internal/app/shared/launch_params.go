package shared

import (
	"strings"

	"odea/server/internal/domain"
)

// LevelFallbackOf reads the level fallback recorded in launch or handoff
// parameters, nil when there is none.
func LevelFallbackOf(params map[string]any) *domain.LevelFallback {
	raw, ok := params["level_fallback"].(map[string]any)
	if !ok {
		return nil
	}
	return recordedLevelFallback(JSONString(raw, "requested"), JSONString(raw, "obtained"), JSONString(raw, "reason"))
}

// StoredLevelFallback is LevelFallbackOf for stored parameters read field by field.
func StoredLevelFallback(params StoredObject) *domain.LevelFallback {
	raw, ok := StoredValue[StoredObject](params["level_fallback"])
	if !ok {
		return nil
	}
	return recordedLevelFallback(raw.String("requested"), raw.String("obtained"), raw.String("reason"))
}

// recordedLevelFallback: a fallback without the level asked for says nothing.
func recordedLevelFallback(requested, obtained, reason string) *domain.LevelFallback {
	if requested == "" {
		return nil
	}
	return &domain.LevelFallback{Requested: requested, Obtained: obtained, Reason: reason}
}

// JSONString returns the first trimmed non-empty string found at any of keys in m.
func JSONString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if m == nil {
			return ""
		}
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
