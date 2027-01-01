package domain

type StructureVerdict string

const (
	StructureVerdictYes       StructureVerdict = "yes"
	StructureVerdictAgreement StructureVerdict = "agreement"
	StructureVerdictNo        StructureVerdict = "no"
)

func AllStructureVerdicts() []StructureVerdict {
	return []StructureVerdict{StructureVerdictYes, StructureVerdictAgreement, StructureVerdictNo}
}

func (value StructureVerdict) Valid() bool { return inList(value, AllStructureVerdicts()) }
