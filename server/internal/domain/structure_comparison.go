package domain

type StructureComparison struct {
	Effect   StructureEffect
	Approver PlanParty
	Changes  []StructureChange
	Ready    []StructureReadySeat
}
