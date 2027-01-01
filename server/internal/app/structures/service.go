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
	changes       structuresports.ChangeRepository
	callers       structuresports.CallerRepository
	owners        structuresports.OwnerRepository
	threads       structuresports.StandingThreadRepository
	threadEntries structuresports.StandingThreadEntryRepository
	crewDocuments structuresports.CrewDocumentRepository
	settler       agreementSettler
	bus           ports.EventBus
	clock         ports.Clock
}

func NewService(txMgr ports.TxManager, stores Stores, bus ports.EventBus, clock ports.Clock) *Service {
	return &Service{
		txMgr: txMgr, structures: stores.Structures, versions: stores.Versions, documents: stores.Documents,
		crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, changes: stores.Changes, callers: stores.Callers,
		owners: stores.Owners, threads: stores.Threads, threadEntries: stores.ThreadEntries, crewDocuments: stores.CrewDocuments, bus: bus, clock: clock,
		settler: agreementSettler{agreements: stores.Agreements, relays: stores.Relays, clock: clock},
	}
}
