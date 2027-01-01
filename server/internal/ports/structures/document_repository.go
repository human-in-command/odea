package structures

import "context"

type DocumentRepository interface {
	ReadableDocumentTitles(ctx context.Context, userID int64, documentIDs []int64) (map[int64]string, error)
	ListDocumentThreads(ctx context.Context, documentIDs []int64) (map[int64][]int64, error)
}
