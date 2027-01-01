package domain

type CrewPin struct {
	Key         PlanDocumentKey
	DocumentID  int64
	StructureID int64
	Version     int
}

func (version StructureVersion) PinsOf(thread PlanThread, chosen map[PlanDocumentKey]int64) []CrewPin {
	var pins []CrewPin
	for _, key := range thread.Documents {
		documentID, named := chosen[key]
		if !named {
			documentID = version.Documents[key]
		}
		if documentID > 0 {
			pins = append(pins, CrewPin{Key: key, DocumentID: documentID, StructureID: version.StructureID, Version: version.Number})
		}
	}
	return pins
}
