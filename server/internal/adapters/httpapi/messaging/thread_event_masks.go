package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// Names agents field by field: one handle can stand twice through two sessions of one agent,
// each reading its own role (#943).
func sanitizeSystemEventDataWithMasks(data httpx.EventData, masks []domain.AgentTextMask) httpx.EventData {
	return sanitizeSystemEventObject(data, masks, "")
}

func sanitizeSystemEventObject(data domain.LineFields, masks []domain.AgentTextMask, prefix string) domain.LineFields {
	if len(data) == 0 || len(masks) == 0 {
		return data
	}
	out := make(domain.LineFields, len(data))
	for k, v := range data {
		out[k] = sanitizeSystemEventValueWithMasks(v, masks, prefix+k)
	}
	return out
}

func sanitizeSystemEventValueWithMasks(v any, masks []domain.AgentTextMask, field string) any {
	switch tv := v.(type) {
	case string:
		return domain.SanitizeLineField(tv, masks, field)
	case domain.LineFields:
		return sanitizeSystemEventObject(tv, masks, field+".")
	case []any:
		cp := make([]any, len(tv))
		for i, elem := range tv {
			cp[i] = sanitizeSystemEventValueWithMasks(elem, masks, field)
		}
		return cp
	case []string:
		cp := make([]string, len(tv))
		for i, s := range tv {
			cp[i] = domain.SanitizeLineField(s, masks, field)
		}
		return cp
	default:
		return v
	}
}
