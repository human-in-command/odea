package structures

import (
	"time"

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
	threadLinks   structuresports.ThreadLinkRepository
	crewDocuments structuresports.CrewDocumentRepository
	settler       agreementSettler
	awaited       structuresports.AttentionRepository
	works         structuresports.CrewWorkRepository
	agreements    structuresports.AgreementRepository
	readable      threadAudience
	waiting       structuresports.WaitingChangeRepository
	readyWaits    structuresports.ReadyWaitRepository
	places        structuresports.SeatPlaceRepository
	work          structuresports.SeatWorkRepository
	threadChanges structuresports.StandingThreadChangeRepository
	occupants     structuresports.SeatOccupantRepository
	releases      structuresports.SeatReleaseRepository
	pauses        structuresports.CrewPauseRepository
	location      *time.Location
	stopper       structuresports.SessionStopper
	bus           ports.EventBus
	clock         ports.Clock
}

func NewService(txMgr ports.TxManager, stores Stores, bus ports.EventBus, clock ports.Clock) *Service {
	return &Service{
		txMgr: txMgr, structures: stores.Structures, versions: stores.Versions, documents: stores.Documents,
		crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, loads: stores.Loads, changes: stores.Changes, callers: stores.Callers,
		owners: stores.Owners, threadAccess: stores.ThreadAccess, threads: stores.Threads, threadEntries: stores.ThreadEntries,
		threadLinks:   stores.ThreadLinks,
		crewDocuments: stores.CrewDocuments, waiting: stores.Waiting, readyWaits: stores.ReadyWaits, places: stores.Places, work: stores.Work, threadChanges: stores.ThreadChanges,
		occupants: stores.Occupants, releases: stores.Releases, bus: bus, clock: clock,
		awaited: stores.Attention, works: stores.Works, agreements: stores.Agreements, readable: stores.Readable,
		settler: agreementSettler{agreements: stores.Agreements, relays: stores.Relays, clock: clock},
	}
}

func (s *Service) SetSessionStopper(stopper structuresports.SessionStopper) { s.stopper = stopper }

func (s *Service) SetCrewPauses(pauses structuresports.CrewPauseRepository, location *time.Location) {
	s.pauses, s.location = pauses, location
}
