package domain

import "slices"

func (change StructureChangeRecord) SeenWith(crews []CrewAtWork) StructureChangeRecord {
	var named []StructureChangeCrew
	for _, touched := range change.Crews {
		if slices.ContainsFunc(crews, func(crew CrewAtWork) bool { return crew.ID == touched.CrewID }) {
			named = append(named, touched)
		}
	}
	change.Crews, change.HiddenCrews = named, len(change.Crews)-len(named)
	return change
}

func (change StructureChangeRecord) IsApplied() bool { return change.State == StructureChangeApplied }
