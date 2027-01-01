package structures

import structuresports "odea/server/internal/ports/structures"

type Stores struct {
	Structures structuresports.StructureRepository
	Versions   structuresports.VersionRepository
	Documents  structuresports.DocumentRepository
	Threads    structuresports.ThreadReader
	Crews      structuresports.CrewRepository
	Locks      structuresports.CrewLockRepository
	Seats      structuresports.CrewSeatRepository
	Loads      structuresports.SeatLoadRepository
	Changes    structuresports.ChangeRepository
	Callers    structuresports.CallerRepository
	Owners     structuresports.OwnerRepository
}
