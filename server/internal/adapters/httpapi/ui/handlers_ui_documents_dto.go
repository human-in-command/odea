package ui

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type deckViewCountsJSON struct {
	ForMe    int `json:"for_me"`
	ToDecide int `json:"to_decide"`
	Notes    int `json:"notes"`
	Filed    int `json:"filed"`
	Archived int `json:"archived"`
	New      int `json:"new"`
}

// DeckInboxItemJSON is one row of GET /api/v3/ui/documents and For You document lists.
type DeckInboxItemJSON struct {
	ID                   int64                          `json:"id"`
	ThreadID             int64                          `json:"thread_id"`
	ThreadSubject        string                         `json:"thread_subject"`
	OriginThreadID       int64                          `json:"origin_thread_id"`
	OriginThreadSubject  string                         `json:"origin_thread_subject"`
	IsOrigin             bool                           `json:"is_origin"`
	AccessMode           domain.DeckAccessMode          `json:"access_mode"`
	AttachedThreads      []httpx.DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount        int                            `json:"attached_count"`
	Title                string                         `json:"title"`
	Nature               domain.DeckNature              `json:"nature"`
	Audience             domain.DeckAudience            `json:"audience"`
	DeckState            string                         `json:"deck_state"`
	Answered             bool                           `json:"answered,omitempty"`
	Round                int                            `json:"round"`
	ToReview             int                            `json:"to_review"`
	Blocks               int                            `json:"blocks"`
	ActivityAt           string                         `json:"activity_at"`
	SeenAt               *string                        `json:"seen_at"`
	News                 httpx.DeckNewsJSON             `json:"news"`
	State                domain.ForYouItemState         `json:"state"`
	Comment              *domain.DeckInboxComment       `json:"comment"`
	OpenedAt             *string                        `json:"opened_at"`
	FiledAt              *string                        `json:"filed_at"`
	ArchivedAt           *string                        `json:"archived_at"`
	Pinned               bool                           `json:"pinned"`
	PinnedAt             *string                        `json:"pinned_at"`
	PinnedBy             *string                        `json:"pinned_by"`
	Author               string                         `json:"author"`
	AuthorRole           *string                        `json:"author_role"`
	ThreadState          domain.ThreadState             `json:"thread_state"`
	CreatedAt            string                         `json:"created_at"`
	VersionMax           int                            `json:"version_max"`
	Resuming             bool                           `json:"resuming"`
	Turn                 domain.DeckTurn                `json:"turn"`
	Question             *string                        `json:"question"`
	Decisions            int                            `json:"decisions"`
	ReadyAt              *string                        `json:"ready_at"`
	PreviewAttachmentIDs []int64                        `json:"preview_attachment_ids"`
	Excerpt              string                         `json:"excerpt"`
	HasImages            bool                           `json:"has_images"`
	HasText              bool                           `json:"has_text"`
	HasFiles             bool                           `json:"has_files"`
	Spaces               *[]string                      `json:"spaces,omitempty"`
	AllSpaces            *bool                          `json:"all_spaces,omitempty"`
	ContextProjects      *[]string                      `json:"context_projects,omitempty"`
	ColorHex             string                         `json:"color_hex,omitempty"`
	ColorSlot            *int                           `json:"color_slot,omitempty"`
	Reader               *apiv3.DeckReaderSummary       `json:"reader,omitempty"`
	Preparation          *apiv3.DeckPreparation         `json:"preparation,omitempty"`
}
