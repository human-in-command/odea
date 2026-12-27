package apiv3

import "strings"

type AllowancePlanUnit string

const (
	AllowancePlanUnitPercent  AllowancePlanUnit = "percent"
	AllowancePlanUnitRequests AllowancePlanUnit = "requests"
	AllowancePlanUnitTokens   AllowancePlanUnit = "tokens"
)

func AllAllowancePlanUnits() []AllowancePlanUnit {
	return []AllowancePlanUnit{
		AllowancePlanUnitPercent,
		AllowancePlanUnitRequests,
		AllowancePlanUnitTokens,
	}
}

func (u AllowancePlanUnit) Valid() bool {
	switch u {
	case AllowancePlanUnitPercent, AllowancePlanUnitRequests, AllowancePlanUnitTokens:
		return true
	default:
		return false
	}
}

func ParseAllowancePlanUnit(raw string) (AllowancePlanUnit, bool) {
	unit := AllowancePlanUnit(strings.ToLower(strings.TrimSpace(raw)))
	return unit, unit.Valid()
}
