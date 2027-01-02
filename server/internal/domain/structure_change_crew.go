package domain

import "time"

type StructureChangeCrew struct {
	CrewID            int64
	CrewName          string
	FormerStructureID int64
	FormerVersion     int
	FormerMode        CrewMode
	Mode              CrewMode
	State             CrewChangeState
	SettledAt         *time.Time
}
