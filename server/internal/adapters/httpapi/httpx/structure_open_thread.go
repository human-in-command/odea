package httpx

import "odea/server/internal/domain"

type StructureOpenThreadJSON struct {
	Key       domain.PlanThreadKey        `json:"key"`
	Name      string                      `json:"name"`
	Documents []structureOpenDocumentJSON `json:"documents"`
}

type structureOpenDocumentJSON struct {
	Key   domain.PlanDocumentKey `json:"key"`
	ID    int64                  `json:"id,omitempty"`
	Title string                 `json:"title,omitempty"`
}

func StructureOpenThreadsOf(threads []domain.PlanThread, documents map[domain.PlanDocumentKey]int64, titles map[int64]string) []StructureOpenThreadJSON {
	shown := make([]StructureOpenThreadJSON, 0, len(threads))
	for _, thread := range threads {
		pinned := make([]structureOpenDocumentJSON, 0, len(thread.Documents))
		for _, key := range thread.Documents {
			pinned = append(pinned, structureOpenDocumentJSON{Key: key, ID: documents[key], Title: titles[documents[key]]})
		}
		shown = append(shown, StructureOpenThreadJSON{Key: thread.Key, Name: thread.Name, Documents: pinned})
	}
	return shown
}
