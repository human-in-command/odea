package structures

import (
	"time"

	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

type Service struct {
	txMgr          ports.TxManager
	structures     structuresports.StructureRepository
	versions       structuresports.VersionRepository
	documents      structuresports.DocumentRepository
	crews          structuresports.CrewRepository
	locks          structuresports.CrewLockRepository
	seats          structuresports.CrewSeatRepository
	loads          structuresports.SeatLoadRepository
	changes        structuresports.ChangeRepository
	callers        structuresports.CallerRepository
	owners         structuresports.OwnerRepository
	threadAccess   structuresports.ThreadReader
	threads        structuresports.StandingThreadRepository
	threadEntries  structuresports.StandingThreadEntryRepository
	threadLinks    structuresports.ThreadLinkRepository
	crewDocuments  structuresports.CrewDocumentRepository
	planWakeups    structuresports.PlanWakeupRepository
	settler        agreementSettler
	awaited        structuresports.AttentionRepository
	works          structuresports.CrewWorkRepository
	agreements     structuresports.AgreementRepository
	readable       threadAudience
	waiting        structuresports.WaitingChangeRepository
	readyWaits     structuresports.ReadyWaitRepository
	places         structuresports.SeatPlaceRepository
	work           structuresports.SeatWorkRepository
	threadChanges  structuresports.StandingThreadChangeRepository
	occupants      structuresports.SeatOccupantRepository
	releases       structuresports.SeatReleaseRepository
	pauses         structuresports.CrewPauseRepository
	fillSources    structuresports.CrewFillSourceRepository
	launcher       structuresports.SeatReinforcementLauncher
	stopper        structuresports.SessionStopper
	bus            ports.EventBus
	clock          ports.Clock
	location       *time.Location
	figures        structuresports.FigureRepository
	removalPreview structuresports.CrewRemovalPreviewRepository
}

func NewService(txMgr ports.TxManager, stores Stores, bus ports.EventBus, clock ports.Clock) *Service {
	return &Service{
		txMgr: txMgr, structures: stores.Structures, versions: stores.Versions, documents: stores.Documents,
		crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, loads: stores.Loads, changes: stores.Changes, callers: stores.Callers,
		owners: stores.Owners, threadAccess: stores.ThreadAccess, threads: stores.Threads, threadEntries: stores.ThreadEntries,
		threadLinks:   stores.ThreadLinks,
		crewDocuments: stores.CrewDocuments, planWakeups: stores.PlanWakeups, waiting: stores.Waiting, readyWaits: stores.ReadyWaits, places: stores.Places, work: stores.Work, threadChanges: stores.ThreadChanges,
		occupants: stores.Occupants, releases: stores.Releases, bus: bus, clock: clock, figures: stores.Figures,
		removalPreview: stores.RemovalPreview,
		awaited:        stores.Attention, works: stores.Works, agreements: stores.Agreements, readable: stores.Readable,
		settler: agreementSettler{agreements: stores.Agreements, relays: stores.Relays, clock: clock},
	}
}

func (s *Service) SetLocation(loc *time.Location) {
	s.location = loc
}

func (s *Service) SetSessionStopper(stopper structuresports.SessionStopper) { s.stopper = stopper }

func (s *Service) SetCrewPauses(pauses structuresports.CrewPauseRepository, location *time.Location) {
	s.pauses, s.location = pauses, location
}

func (s *Service) SetCrewFiller(sources structuresports.CrewFillSourceRepository, launcher structuresports.SeatReinforcementLauncher) {
	s.fillSources, s.launcher = sources, launcher
}
