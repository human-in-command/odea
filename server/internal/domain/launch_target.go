package domain

type LaunchTarget struct {
	InstallationID *int64
	AccountID      *int64
	Tool           string
	Model          string
	Provider       string
}
