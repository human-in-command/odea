package httpx

import "odea/server/internal/domain"

type StructureDocumentJSON struct {
	ID    int64  `json:"id"`
	Title string `json:"title,omitempty"`
}

func StructureDocumentsOf(documents map[domain.PlanDocumentKey]int64, titles map[int64]string) map[domain.PlanDocumentKey]StructureDocumentJSON {
	shown := make(map[domain.PlanDocumentKey]StructureDocumentJSON, len(documents))
	for key, documentID := range documents {
		shown[key] = StructureDocumentJSON{ID: documentID, Title: titles[documentID]}
	}
	return shown
}
