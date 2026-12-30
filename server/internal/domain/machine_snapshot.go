package domain

type MachineSnapshot struct {
	ID            int64
	Name          string
	Online        bool
	Installations []Installation
	Observed      []MachineAccountAccess
	Choices       []InventoryChoice
}
