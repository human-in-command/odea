package domain

import (
	"slices"

	"odea/shared/apiv3"
)

type StructureCaller struct {
	IsOwner      bool
	Sessions     []int64
	Lineage      int64
	CrewID       int64
	Seat         SeatKey
	IsLiaison    bool
	RepositoryID *int64
}

func (caller StructureCaller) isOneOf(sessionID *int64) bool {
	return sessionID != nil && slices.Contains(caller.Sessions, *sessionID)
}

func (caller StructureCaller) Sees(crew CrewAtWork) bool {
	sharesRepository := caller.RepositoryID != nil && crew.RepositoryID != nil && *caller.RepositoryID == *crew.RepositoryID
	return caller.IsOwner || crew.ID == caller.CrewID || sharesRepository || caller.isOneOf(crew.InstalledBy)
}

func (caller StructureCaller) CheckReader() *Refusal {
	if !caller.IsLiaison {
		return nil
	}
	return Forbidden(apiv3.CodeAccessDenied, "A liaison session talks to people outside: it does not read the structures of its owner.",
		"Ask the agent that launched you, or the owner.")
}
