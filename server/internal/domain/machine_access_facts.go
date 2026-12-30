package domain

type MachineAccessFacts struct {
	Account        ToolAccount
	MachineAllowed bool
	MachineOnline  bool
	Installations  []Installation
	Observed       *MachineAccountAccess
}
