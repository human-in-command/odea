package structures

import structuresports "odea/server/internal/ports/structures"

type Stores struct {
	Structures     structuresports.StructureRepository
	Versions       structuresports.VersionRepository
	Documents      structuresports.DocumentRepository
	Crews          structuresports.CrewRepository
	Locks          structuresports.CrewLockRepository
	Seats          structuresports.CrewSeatRepository
	Loads          structuresports.SeatLoadRepository
	Changes        structuresports.ChangeRepository
	Callers        structuresports.CallerRepository
	Owners         structuresports.OwnerRepository
	ThreadAccess   structuresports.ThreadReader
	Threads        structuresports.StandingThreadRepository
	ThreadEntries  structuresports.StandingThreadEntryRepository
	ThreadLinks    structuresports.ThreadLinkRepository
	CrewDocuments  structuresports.CrewDocumentRepository
	PlanWakeups    structuresports.PlanWakeupRepository
	Agreements     structuresports.AgreementRepository
	Relays         structuresports.RelayRepository
	Attention      structuresports.AttentionRepository
	Works          structuresports.CrewWorkRepository
	Readable       threadAudience
	Waiting        structuresports.WaitingChangeRepository
	ReadyWaits     structuresports.ReadyWaitRepository
	Places         structuresports.SeatPlaceRepository
	Work           structuresports.SeatWorkRepository
	ThreadChanges  structuresports.StandingThreadChangeRepository
	Occupants      structuresports.SeatOccupantRepository
	Releases       structuresports.SeatReleaseRepository
	Figures        structuresports.FigureRepository
	RemovalPreview structuresports.CrewRemovalPreviewRepository
}
