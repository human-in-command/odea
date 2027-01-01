package structures

import structuresports "odea/server/internal/ports/structures"

type Stores struct {
	Structures    structuresports.StructureRepository
	Versions      structuresports.VersionRepository
	Documents     structuresports.DocumentRepository
	Crews         structuresports.CrewRepository
	Locks         structuresports.CrewLockRepository
	Seats         structuresports.CrewSeatRepository
	Loads         structuresports.SeatLoadRepository
	Changes       structuresports.ChangeRepository
	Callers       structuresports.CallerRepository
	Owners        structuresports.OwnerRepository
	ThreadAccess  structuresports.ThreadReader
	Threads       structuresports.StandingThreadRepository
	ThreadEntries structuresports.StandingThreadEntryRepository
	CrewDocuments structuresports.CrewDocumentRepository
	PlanWakeups   structuresports.PlanWakeupRepository
	Waiting       structuresports.WaitingChangeRepository
	Places        structuresports.SeatPlaceRepository
	Work          structuresports.SeatWorkRepository
	ThreadChanges structuresports.StandingThreadChangeRepository
}
