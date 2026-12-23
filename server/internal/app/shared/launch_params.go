package shared

import "odea/server/internal/domain"

// StoredLevelFallback reads the level fallback recorded in launch or handoff
// parameters, nil when there is none.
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
