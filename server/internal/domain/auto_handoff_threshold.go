package domain

import "math"

// Caps the automatic handoff threshold at a fraction of the session's known context window.
// Smaller windows (e.g. 200k tokens) then relay before saturating, even when the global absolute threshold is higher.
const (
	AutoHandoffContextMaxRatio = 0.80
	AutoHandoffInTurnFactor    = 1.30
	AutoHandoffInTurnMaxRatio  = 0.95
)

func AutoHandoffEffectiveThreshold(globalThreshold int, contextMax *int) int {
	if globalThreshold <= 0 {
		return 0
	}
	if contextMax == nil || *contextMax <= 0 {
		return globalThreshold
	}
	relativeCap := int(math.Round(float64(*contextMax) * AutoHandoffContextMaxRatio))
	if relativeCap < 1 {
		relativeCap = 1
	}
	if relativeCap < globalThreshold {
		return relativeCap
	}
	return globalThreshold
}

// Smaller windows, where 1.3 * 0.80 = 1.04 > 1.0, still trigger an emergency handoff before saturating:
// that is why the ceiling is also capped at 0.95x of the known context window.
func AutoHandoffInTurnCap(effectiveThreshold int, contextMax *int) float64 {
	if effectiveThreshold <= 0 {
		return 0
	}
	capVal := float64(effectiveThreshold) * AutoHandoffInTurnFactor
	if contextMax != nil && *contextMax > 0 {
		windowCap := float64(*contextMax) * AutoHandoffInTurnMaxRatio
		if windowCap < capVal {
			capVal = windowCap
		}
	}
	return capVal
}
