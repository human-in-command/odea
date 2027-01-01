package domain

import (
	"fmt"
	"maps"
	"slices"
)

func CheckDefaultDocuments(plan StructurePlan, documents map[PlanDocumentKey]int64) *Refusal {
	named := map[PlanDocumentKey]bool{}
	for _, thread := range slices.Concat(plan.Threads, plan.Templates) {
		for _, key := range thread.Documents {
			named[key] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(documents)) {
		if !named[key] {
			return planRefusal(PlanProblemDocumentUnnamed, "document", string(key), "documents",
				fmt.Sprintf("A document is given for the key %q, which no thread of the plan names.", key),
				"Name this key among the pinned documents of a thread, or remove the document.")
		}
	}
	return nil
}

func CheckReadableDocuments(documents map[PlanDocumentKey]int64, readable map[int64]string) *Refusal {
	for _, key := range slices.Sorted(maps.Keys(documents)) {
		if _, found := readable[documents[key]]; !found {
			return planRefusal(PlanProblemDocumentNotFound, "document", string(key), "documents",
				fmt.Sprintf("Document %d, given for the key %q, was not found.", documents[key], key),
				"Give the number of a document that the owner of the structure can read, or remove it.")
		}
	}
	return nil
}

func (plan StructurePlan) KeptDocuments(documents map[PlanDocumentKey]int64) map[PlanDocumentKey]int64 {
	kept := map[PlanDocumentKey]int64{}
	for _, thread := range slices.Concat(plan.Threads, plan.Templates) {
		for _, key := range thread.Documents {
			if documentID, given := documents[key]; given {
				kept[key] = documentID
			}
		}
	}
	return kept
}
