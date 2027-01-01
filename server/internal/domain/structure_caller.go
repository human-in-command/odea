package domain

import "slices"

type StructureCaller struct {
	IsOwner      bool
	Sessions     []int64
	Lineage      int64
	CrewID       int64
	RepositoryID *int64
}

func (caller StructureCaller) isOneOf(sessionID *int64) bool {
	return sessionID != nil && slices.Contains(caller.Sessions, *sessionID)
}

func (caller StructureCaller) Sees(crew CrewAtWork) bool {
	sharesRepository := caller.RepositoryID != nil && crew.RepositoryID != nil && *caller.RepositoryID == *crew.RepositoryID
	return caller.IsOwner || crew.ID == caller.CrewID || sharesRepository || caller.isOneOf(crew.InstalledBy)
}
