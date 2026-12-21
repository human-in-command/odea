package content

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// DocumentResponse aliases apiv3.DocumentResponse.
type DocumentResponse = apiv3.DocumentResponse

type documentHumanState = apiv3.DocumentHumanState

type documentListItemResponse = apiv3.DocumentListItemResponse

type documentListResponse = apiv3.DocumentListResponse

type documentDetailResponse = apiv3.DocumentDetailResponse

type documentReplaceResponse = apiv3.DocumentReplaceResponse

type documentMessageLine = apiv3.DocumentMessageLine

func DocumentToJSON(d domain.Document, includeContent bool) DocumentResponse {
	out := DocumentResponse{
		ID:         d.ID,
		ThreadID:   d.ThreadID,
		DeckID:     d.DeckID,
		Title:      d.Title,
		Version:    d.Version,
		Author:     httpx.ActorIdentityToJSON(d.Author),
		Audience:   domain.DocumentAudience(d.Audience),
		Pinned:     d.PinnedAt != nil,
		PinnedAt:   httpx.OptionalTimeString(d.PinnedAt),
		PinnedBy:   httpx.OptionalString(d.PinnedBy),
		CreatedAt:  d.CreatedAt.UTC().Format(time.RFC3339Nano),
		ArchivedAt: httpx.OptionalTimeString(d.ArchivedAt),
		ArchivedBy: httpx.OptionalString(d.ArchivedBy),
		SecretLike: []string{},
	}
	if includeContent {
		content := d.Content
		out.Content = &content
	}
	return out
}

func documentHumanStateJSON(humanName string) documentHumanState {
	return documentHumanState{Human: httpx.OptionalString(humanName), State: "new"}
}

// applyDocumentPreview copies the deck preview onto a list item, keeping an empty
// attachment list rather than a null one.
func applyDocumentPreview(item *documentListItemResponse, p DeckPreview) {
	ids := p.PreviewAttachmentIDs
	if ids == nil {
		ids = []int64{}
	}
	item.PreviewAttachmentIDs = ids
	item.Excerpt = p.Excerpt
	item.HasImages = p.HasImages
	item.HasText = p.HasText
	item.HasFiles = p.HasFiles
}
