package structures

import (
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

type AgreementStores struct {
	Agreements structuresports.AgreementRepository
	Waits      structuresports.AgreementWaitRepository
	Relays     structuresports.RelayRepository
	Works      structuresports.CrewWorkRepository
	Crews      structuresports.CrewRepository
	Locks      structuresports.CrewLockRepository
	Seats      structuresports.CrewSeatRepository
	Callers    structuresports.CallerRepository
	Names      ports.PublicAgentNameResolver
}
