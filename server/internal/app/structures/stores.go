package structures

import structuresports "odea/server/internal/ports/structures"

type Stores struct {
	Structures structuresports.StructureRepository
	Versions   structuresports.VersionRepository
	Documents  structuresports.DocumentRepository
	Crews      structuresports.CrewRepository
	Changes    structuresports.ChangeRepository
	Callers    structuresports.CallerRepository
}
