package structures

import structuresports "odea/server/internal/ports/structures"

type Stores struct {
	Structures    structuresports.StructureRepository
	Versions      structuresports.VersionRepository
	Documents     structuresports.DocumentRepository
	Crews         structuresports.CrewRepository
	Locks         structuresports.CrewLockRepository
	Seats         structuresports.CrewSeatRepository
	Changes       structuresports.ChangeRepository
	Callers       structuresports.CallerRepository
	Owners        structuresports.OwnerRepository
	Threads       structuresports.StandingThreadRepository
	ThreadEntries structuresports.StandingThreadEntryRepository
	ThreadLinks   structuresports.ThreadLinkRepository
	CrewDocuments structuresports.CrewDocumentRepository
}
