package ui

import "time"

type UIQuotaKeyEntrustment struct {
	State     string
	Failure   string
	Machine   string
	ExpiresAt time.Time
}
