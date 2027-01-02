package domain

import "time"

type StructureOriginReading struct {
	Origin       StructureOrigin
	Audience     CrewAudience
	WakeupNumber int64
	LinkedAt     *time.Time
}
