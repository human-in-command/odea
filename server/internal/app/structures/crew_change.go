package structures

import "odea/server/internal/domain"

type crewChange struct {
	record    domain.StructureChangeRecord
	target    domain.StructureVersion
	moves     []domain.CrewMove
	documents map[domain.PlanDocumentKey]int64
	onInstall func(domain.Crew)
	onMissed  func([]domain.MissedWakeupNotice)
	missed    []domain.MissedWakeupNotice
	onResumed func([]resumedCrewNotice)
	resumed   []resumedCrewNotice
}

func (change crewChange) touched() []domain.StructureChangeCrew {
	touched := make([]domain.StructureChangeCrew, 0, len(change.moves))
	for _, move := range change.moves {
		touched = append(touched, formerCrew(move.Crew, move.NextMode()))
	}
	return touched
}

func (change crewChange) structureIDs() []int64 {
	structureIDs := []int64{change.record.StructureID}
	for _, move := range change.moves {
		structureIDs = append(structureIDs, move.Crew.StructureID)
	}
	return structureIDs
}

func (change crewChange) crewIDs() []int64 {
	crewIDs := make([]int64, 0, len(change.moves))
	for _, move := range change.moves {
		crewIDs = append(crewIDs, move.Crew.ID)
	}
	return crewIDs
}

func formerCrew(crew domain.CrewAtWork, mode domain.CrewMode) domain.StructureChangeCrew {
	return domain.StructureChangeCrew{
		CrewID: crew.ID, CrewName: crew.Name, FormerStructureID: crew.StructureID, FormerVersion: crew.Version, FormerMode: crew.Mode, Mode: mode,
	}
}
