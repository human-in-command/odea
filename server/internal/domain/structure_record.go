package domain

import "time"

type StructureRecord struct {
	ID            int64
	OwnerUserID   int64
	Name          string
	Purpose       string
	Layout        StructureLayout
	LastVersion   int
	LastValidated int
	CreatedAt     time.Time
}
