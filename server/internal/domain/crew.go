package domain

import "time"

type Crew struct {
	ID           int64
	StructureID  int64
	Version      int
	RepositoryID *int64
	Name         string
	Mode         CrewMode
	CreatedAt    time.Time
	RemovedAt    *time.Time
	PausedAt     *time.Time
	PausedBySeat SeatKey
}

func (crew Crew) FollowedVersion(lastValidated int) int {
	if lastValidated > 0 {
		return lastValidated
	}
	return crew.Version
}
