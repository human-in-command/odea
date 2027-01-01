package domain

type StructureSnapshot struct {
	Structure Structure
	Documents map[PlanDocumentKey]int64
}
