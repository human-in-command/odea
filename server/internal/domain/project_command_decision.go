package domain

import "time"

type ProjectCommandDecision struct {
	Folder      string
	Fingerprint string
	Approve     bool
	DecidedBy   string
	DecidedAt   time.Time
}
