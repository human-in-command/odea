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
	f := &domain.LevelFallback{
		Requested: JSONString(raw, "requested"),
		Obtained:  JSONString(raw, "obtained"),
		Reason:    JSONString(raw, "reason"),
	}
	if f.Requested == "" {
		return nil
	}
	return f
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
