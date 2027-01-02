package structures

import "odea/server/internal/domain"

type heldCrew struct {
	editor    domain.StructureEditor
	caller    domain.StructureCaller
	crew      domain.CrewAtWork
	version   domain.StructureVersion
	onMissed  func([]domain.MissedWakeupNotice)
	onResumed func([]resumedCrewNotice)
}
