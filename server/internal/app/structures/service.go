package structures

import (
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

type Service struct {
	txMgr         ports.TxManager
	structures    structuresports.StructureRepository
	versions      structuresports.VersionRepository
	documents     structuresports.DocumentRepository
	crews         structuresports.CrewRepository
	locks         structuresports.CrewLockRepository
	seats         structuresports.CrewSeatRepository
	loads         structuresports.SeatLoadRepository
	changes       structuresports.ChangeRepository
	callers       structuresports.CallerRepository
	owners        structuresports.OwnerRepository
	threadAccess  structuresports.ThreadReader
	threads       structuresports.StandingThreadRepository
	threadEntries structuresports.StandingThreadEntryRepository
	crewDocuments structuresports.CrewDocumentRepository
	bus           ports.EventBus
	clock         ports.Clock
}

func NewService(txMgr ports.TxManager, stores Stores, bus ports.EventBus, clock ports.Clock) *Service {
	return &Service{
		txMgr: txMgr, structures: stores.Structures, versions: stores.Versions, documents: stores.Documents,
		crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, loads: stores.Loads, changes: stores.Changes, callers: stores.Callers,
		owners: stores.Owners, threadAccess: stores.ThreadAccess, threads: stores.Threads, threadEntries: stores.ThreadEntries,
		crewDocuments: stores.CrewDocuments, bus: bus, clock: clock,
	}
}
