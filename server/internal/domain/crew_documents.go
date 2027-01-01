package domain

import "odea/shared/apiv3"

func (editor StructureEditor) CheckCrewDocuments(plan StructurePlan, documents map[PlanDocumentKey]int64) *Refusal {
	if editor.SessionID != nil && len(documents) > 0 {
		return Forbidden(apiv3.CodeNotOwner, "Only the owner names the documents of a crew in place of those of its structure.",
			"Leave the documents out, or ask the owner to name them.")
	}
	return CheckDefaultDocuments(plan, documents)
}
