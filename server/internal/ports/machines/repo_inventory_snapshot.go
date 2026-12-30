package machines

type RepoInventorySnapshot struct {
	Machines      []OwnedMachineNameRow
	Choices       []RepoApprovalInventoryChoiceRow
	Ignored       []MachineIgnoredRepoRow
	Installations []MachineInstallationCapsRow
}
