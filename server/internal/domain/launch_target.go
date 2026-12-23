package domain

// LaunchTarget is where a launch goes: the installation (a tool on a machine),
// the account that pays it and the model. A nil ID is a choice not made.
type LaunchTarget struct {
	InstallationID *int64
	AccountID      *int64
	Tool           string
	Model          string
	Provider       string
}
