package domain

import "time"

type ReinforcementLaunch struct {
	ActionID         int64
	Origin           StructureOrigin
	CallingRequestID *int64
	IdleSince        *time.Time
}
