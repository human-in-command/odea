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
	crews      structuresports.CrewRepository
	changes    structuresports.ChangeRepository
	callers    structuresports.CallerRepository
	clock      ports.Clock
}

func NewService(txMgr ports.TxManager, stores Stores, clock ports.Clock) *Service {
	return &Service{
		txMgr: txMgr, structures: stores.Structures, versions: stores.Versions, documents: stores.Documents,
		crews: stores.Crews, changes: stores.Changes, callers: stores.Callers, clock: clock,
	}
}
