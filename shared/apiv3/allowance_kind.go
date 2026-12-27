package apiv3

import "strings"

type AllowanceKind string

const (
	AllowanceKindPlan   AllowanceKind = "plan"
	AllowanceKindCredit AllowanceKind = "credit"
	AllowanceKindSlots  AllowanceKind = "slots"
)

func AllAllowanceKinds() []AllowanceKind {
	return []AllowanceKind{AllowanceKindPlan, AllowanceKindCredit, AllowanceKindSlots}
}

func (k AllowanceKind) Valid() bool {
	switch k {
	case AllowanceKindPlan, AllowanceKindCredit, AllowanceKindSlots:
		return true
	default:
		return false
	}
}

func ParseAllowanceKind(raw string) (AllowanceKind, bool) {
	kind := AllowanceKind(strings.ToLower(strings.TrimSpace(raw)))
	return kind, kind.Valid()
}
