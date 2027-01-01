package httpx

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func ReplyFileToJSON(f *domain.ReplyFile) *apiv3.ReplyFile {
	if f == nil {
		return nil
	}
	return &apiv3.ReplyFile{ID: f.ID, Name: f.Name, ContentType: f.ContentType, Rank: f.Rank, Total: f.Total}
}
