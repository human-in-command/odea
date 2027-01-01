package structures

import structuresports "odea/server/internal/ports/structures"

type AgreementStores struct {
	Agreements structuresports.AgreementRepository
	Relays     structuresports.RelayRepository
	Works      structuresports.CrewWorkRepository
	Locks      structuresports.CrewLockRepository
	Seats      structuresports.CrewSeatRepository
	Callers    structuresports.CallerRepository
}
