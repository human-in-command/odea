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

func HasClosedDocument(documents map[PlanDocumentKey]int64, readable map[int64]string) bool {
	for _, documentID := range documents {
		if _, found := readable[documentID]; !found {
			return true
		}
	}
	return false
}

func CheckAgentDocuments(former, next StructureSnapshot, readable map[int64]string) *Refusal {
	for _, key := range slices.Sorted(maps.Keys(next.Documents)) {
		if _, found := readable[next.Documents[key]]; found {
			continue
		}
		if former.Documents[key] != next.Documents[key] {
			return closedDocument(key)
		}
		before, after := former.Structure.Plan, next.Structure.Plan
		if refusal := checkClosedPins(key, before.Threads, after.Threads); refusal != nil {
			return refusal
		}
		if refusal := checkClosedPins(key, before.Templates, after.Templates); refusal != nil {
			return refusal
		}
	}
	return nil
}

func checkClosedPins(key PlanDocumentKey, before, after []PlanThread) *Refusal {
	for _, thread := range after {
		if !slices.Contains(thread.Documents, key) {
			continue
		}
		former := findPlanThread(before, thread.Key)
		if !slices.Contains(former.Documents, key) {
			return closedDocument(key)
		}
		for _, participant := range thread.Participants {
			if !slices.ContainsFunc(former.Participants, participant.isSameParty) {
				return threadRefusal(PlanProblemDocumentNotFound, thread.Key, PlanThreadConstraintParticipants,
					fmt.Sprintf("You cannot read the document pinned under the key %q, so you cannot let someone else into the thread %q that pins it.", key, thread.Name),
					"Leave the participants of this thread as they were, remove the key from it, or ask the owner to make this change.")
			}
		}
	}
	return nil
}

func closedDocument(key PlanDocumentKey) *Refusal {
	return planRefusal(PlanProblemDocumentNotFound, "document", string(key), "documents",
		fmt.Sprintf("You cannot read the document pinned under the key %q, so a plan you write cannot pin it.", key),
		"Take part in the thread this document comes from, remove the key from your text, or ask the owner to make this change.")
}
