package content

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// DocumentResponse is the single-document wire shape: content is only present
// when the reader asked for it (detail reads, not list reads).
type DocumentResponse struct {
	ID         int64                       `json:"id"`
	ThreadID   int64                       `json:"thread_id"`
	DeckID     *int64                      `json:"deck_id"`
	Title      string                      `json:"title"`
	Version    int                         `json:"version"`
	Author     httpx.ActorIdentityResponse `json:"author"`
	Audience   domain.DocumentAudience     `json:"audience"`
	Pinned     bool                        `json:"pinned"`
	PinnedAt   *string                     `json:"pinned_at"`
	PinnedBy   *string                     `json:"pinned_by"`
	CreatedAt  string                      `json:"created_at"`
	ArchivedAt *string                     `json:"archived_at"`
	ArchivedBy *string                     `json:"archived_by"`
	// SecretLike is always an empty array: documents are not scanned for secrets.
	SecretLike []string `json:"secret_like"`
	Content    *string  `json:"content,omitempty"`
}

// documentHumanState is the human read state of a document: a document carries no
// review state of its own today, so every read reports the same default.
type documentHumanState struct {
	Human    *string               `json:"human"`
	State    domain.HumanReadState `json:"state"`
	Comment  *string               `json:"comment"`
	OpenedAt *string               `json:"opened_at"`
	FiledAt  *string               `json:"filed_at"`
}

type documentListItemResponse struct {
	DocumentResponse
	AudienceHuman        *string            `json:"audience_human"`
	Remarks              int                `json:"remarks"`
	HumanState           documentHumanState `json:"human_state"`
	PreviewAttachmentIDs []int64            `json:"preview_attachment_ids"`
	Excerpt              string             `json:"excerpt"`
	HasImages            bool               `json:"has_images"`
	HasText              bool               `json:"has_text"`
	HasFiles             bool               `json:"has_files"`
}

type documentListResponse struct {
	Items      []documentListItemResponse `json:"items"`
	Total      int                        `json:"total"`
	HasMore    bool                       `json:"has_more"`
	NextCursor *string                    `json:"next_cursor"`
}

type documentDetailResponse struct {
	DocumentResponse
	HumanState documentHumanState      `json:"human_state"`
	Refs       *httpx.TextRefsResponse `json:"refs,omitempty"`
}

type documentReplaceResponse struct {
	DocumentResponse
	Unchanged bool                 `json:"unchanged"`
	Line      *documentMessageLine `json:"line,omitempty"`
}

type documentMessageLine struct {
	ID int64 `json:"id"`
}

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
