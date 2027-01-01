package structures

import (
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

type Service struct {
	txMgr      ports.TxManager
	structures structuresports.StructureRepository
	versions   structuresports.VersionRepository
	documents  structuresports.DocumentRepository
	clock      ports.Clock
}

func NewService(txMgr ports.TxManager, structures structuresports.StructureRepository, versions structuresports.VersionRepository,
	documents structuresports.DocumentRepository, clock ports.Clock,
) *Service {
	return &Service{txMgr: txMgr, structures: structures, versions: versions, documents: documents, clock: clock}
}
