package domain

import "time"

type InstalledToolMajor struct {
	Major            string
	Version          string
	CompatStatus     string
	TestedMinVersion string
	TestedMaxVersion string
	UntestedMajor    bool
	IsDefault        bool
	MajorConfirmedBy string
	MajorConfirmedAt *time.Time
	ActiveSessions   int
}
