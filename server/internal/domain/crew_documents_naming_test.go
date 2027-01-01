package domain

import "testing"

func TestOnlyTheOwnerNamesTheDocumentsOfACrew(t *testing.T) {
	session := int64(5)
	agent := StructureEditor{OwnerUserID: 1, SessionID: &session}
	if agent.RefuseNamingDocuments() == nil {
		t.Error("an agent goes back to the documents of the structure")
	}
	if refusal := (StructureEditor{OwnerUserID: 1}).RefuseNamingDocuments(); refusal != nil {
		t.Errorf("the owner is refused: %v", refusal)
	}
	if refusal := agent.CheckCrewDocuments(StructurePlan{}, nil); refusal != nil {
		t.Errorf("an agent that installs without documents: %v", refusal)
	}
}
