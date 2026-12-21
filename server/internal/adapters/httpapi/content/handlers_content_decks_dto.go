package content

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) maskDeckForViewer(ctx context.Context, viewerUserID int64, d *domain.Deck) {
	if d == nil {
		return
	}
	ptrs := []*domain.ActorIdentity{&d.Owner}
	for i := range d.GlobalRemarks {
		ptrs = append(ptrs, &d.GlobalRemarks[i].Author)
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		ptrs = append(ptrs, &b.Author, &b.Owner, &b.UpdatedByActor)
		for j := range b.Remarks {
			ptrs = append(ptrs, &b.Remarks[j].Author)
		}
		for j := range b.OpenProposals {
			ptrs = append(ptrs, &b.OpenProposals[j].Author)
		}
	}
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, viewerUserID, ptrs...)
}

func (h *Handler) maskDecksForViewer(ctx context.Context, viewerUserID int64, list []domain.Deck) {
	if len(list) == 0 {
		return
	}
	ptrs := make([]*domain.ActorIdentity, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i].Owner)
	}
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, viewerUserID, ptrs...)
}

// deckChoiceResponse is one choice offered by a panel of the deck.
type deckChoiceResponse struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Resume bool   `json:"resume"`
}

// DeckThreadLinkResponse is one thread the deck is attached to, besides its origin.
type DeckThreadLinkResponse struct {
	ThreadID      int64                 `json:"thread_id"`
	ThreadSubject string                `json:"thread_subject"`
	ThreadState   domain.ThreadState    `json:"thread_state"`
	IsOrigin      bool                  `json:"is_origin"`
	AccessMode    domain.DeckAccessMode `json:"access_mode"`
	Pinned        bool                  `json:"pinned"`
	PinnedAt      *string               `json:"pinned_at"`
	PinnedBy      *string               `json:"pinned_by"`
	AttachedAt    string                `json:"attached_at"`
}

// DeckResponse is the deck wire shape. Blocks stay the block object's own payload,
// so they are only present when the reader asked for them.
type DeckResponse struct {
	ID                     int64                       `json:"id"`
	ThreadID               int64                       `json:"thread_id"`
	OriginThreadID         int64                       `json:"origin_thread_id"`
	OriginThreadSubject    string                      `json:"origin_thread_subject"`
	IsOrigin               bool                        `json:"is_origin"`
	AccessMode             domain.DeckAccessMode       `json:"access_mode"`
	EffectiveAccessMode    domain.DeckAccessMode       `json:"effective_access_mode"`
	OriginHasActiveGateway bool                        `json:"origin_has_active_gateway"`
	AttachedThreads        []DeckThreadLinkResponse    `json:"attached_threads"`
	AttachedCount          int                         `json:"attached_count"`
	Title                  string                      `json:"title"`
	Nature                 domain.DeckNature           `json:"nature"`
	Choices                []deckChoiceResponse        `json:"choices"`
	LaidOut                bool                        `json:"laid_out"`
	Audience               domain.DocumentAudience     `json:"audience"`
	State                  domain.DeckState            `json:"state"`
	Round                  int                         `json:"round"`
	ReadyAt                *string                     `json:"ready_at"`
	ReviewedAt             *string                     `json:"reviewed_at"`
	LegacyDocumentID       *int64                      `json:"legacy_document_id"`
	Owner                  httpx.ActorIdentityResponse `json:"owner"`
	CreatedAt              string                      `json:"created_at"`
	Archived               bool                        `json:"archived"`
	ArchivedAt             *string                     `json:"archived_at"`
	ArchivedBy             *string                     `json:"archived_by"`
	Pinned                 bool                        `json:"pinned"`
	PinnedAt               *string                     `json:"pinned_at"`
	PinnedBy               *string                     `json:"pinned_by"`
	BlockCount             int                         `json:"block_count"`
	Blocks                 *[]BlockResponse            `json:"blocks,omitempty"`
	Rounds                 *[]deckRoundResponse        `json:"rounds,omitempty"`
}

// deckRoundResponse is one round of the deck timeline.
type deckRoundResponse struct {
	N          int     `json:"n"`
	ReadyAt    *string `json:"ready_at"`
	ReviewedAt *string `json:"reviewed_at"`
}

func deckChoicesToJSON(choices []domain.DeckChoice) []deckChoiceResponse {
	out := make([]deckChoiceResponse, 0, len(choices))
	for _, c := range choices {
		out = append(out, deckChoiceResponse{
			Key:    c.Key,
			Label:  c.Label,
			Resume: c.Resume || c.Key == "a_refaire" || c.Key == "to_redo",
		})
	}
	return out
}

func DeckToJSON(d domain.Deck, includeBlocks bool) DeckResponse {
	state := domain.DeckState(d.State)
	if state == "" {
		state = domain.DeckStateReady
	}
	round := d.Round
	if round <= 0 {
		round = 1
	}
	originThreadID := d.OriginThreadID
	if originThreadID <= 0 {
		originThreadID = d.ThreadID
	}
	accessMode, _ := domain.NormalizeDeckAccessMode(d.AccessMode)
	if accessMode == "" {
		accessMode = domain.DeckAccessModeEdit
	}
	effectiveMode := domain.EffectiveDeckAccessMode(d.IsOrigin, accessMode, d.OriginHasActiveGateway)
	attachedJSON, attachedCount := DeckThreadLinksToJSON(d.AttachedThreads)
	panelCount := 0 // a panel counts once, whatever it holds
	for _, b := range d.Blocks {
		if b.PanelID == nil {
			panelCount++
		}
	}
	out := DeckResponse{
		ID:                     d.ID,
		ThreadID:               d.ThreadID,
		OriginThreadID:         originThreadID,
		OriginThreadSubject:    d.OriginThreadSubject,
		IsOrigin:               d.IsOrigin,
		AccessMode:             domain.DeckAccessMode(accessMode),
		EffectiveAccessMode:    domain.DeckAccessMode(effectiveMode),
		OriginHasActiveGateway: d.OriginHasActiveGateway,
		AttachedThreads:        attachedJSON,
		AttachedCount:          attachedCount,
		Title:                  d.Title,
		Nature:                 domain.DeckNature(d.Nature),
		Choices:                deckChoicesToJSON(domain.DeckChoicesOf(d.Blocks)),
		LaidOut:                domain.DeckLaidOut(d.Blocks),
		Audience:               domain.DocumentAudience(d.Audience),
		State:                  state,
		Round:                  round,
		ReadyAt:                httpx.OptionalTimeString(d.ReadyAt),
		ReviewedAt:             httpx.OptionalTimeString(d.ReviewedAt),
		LegacyDocumentID:       d.LegacyDocumentID,
		Owner:                  httpx.ActorIdentityToJSON(d.Owner),
		CreatedAt:              d.CreatedAt.UTC().Format(time.RFC3339Nano),
		Archived:               d.ArchivedAt != nil,
		ArchivedAt:             httpx.OptionalTimeString(d.ArchivedAt),
		ArchivedBy:             httpx.OptionalString(d.ArchivedBy),
		Pinned:                 d.PinnedAt != nil,
		PinnedAt:               httpx.OptionalTimeString(d.PinnedAt),
		PinnedBy:               httpx.OptionalString(d.PinnedBy),
		BlockCount:             panelCount,
	}
	if includeBlocks {
		blocks := make([]BlockResponse, 0, len(d.Blocks))
		for _, b := range d.Blocks {
			blocks = append(blocks, BlockToJSON(b))
		}
		out.Blocks = &blocks
	}
	return out
}

func deckThreadLinkToJSON(l domain.DeckThreadLink) DeckThreadLinkResponse {
	mode, _ := domain.NormalizeDeckAccessMode(l.AccessMode)
	if mode == "" {
		mode = domain.DeckAccessModeEdit
	}
	return DeckThreadLinkResponse{
		ThreadID:      l.ThreadID,
		ThreadSubject: l.ThreadSubject,
		ThreadState:   domain.ThreadState(l.ThreadState),
		IsOrigin:      l.IsOrigin,
		AccessMode:    domain.DeckAccessMode(mode),
		Pinned:        l.PinnedAt != nil,
		PinnedAt:      httpx.OptionalTimeString(l.PinnedAt),
		PinnedBy:      httpx.OptionalString(l.PinnedBy),
		AttachedAt:    l.AttachedAt.UTC().Format(time.RFC3339Nano),
	}
}

func DeckThreadLinksToJSON(links []domain.DeckThreadLink) ([]DeckThreadLinkResponse, int) {
	out := make([]DeckThreadLinkResponse, 0)
	for _, l := range links {
		if l.IsOrigin {
			continue
		}
		out = append(out, deckThreadLinkToJSON(l))
	}
	return out, len(out)
}

// deckHumanState is the human read state of one deck.
type deckHumanState struct {
	Human    *string               `json:"human"`
	State    domain.HumanReadState `json:"state"`
	Comment  *string               `json:"comment"`
	OpenedAt *string               `json:"opened_at"`
	FiledAt  *string               `json:"filed_at"`
}

// deckListItemResponse is one row of the deck list, with the aggregates its screen
// shows and the preview of the content.
type deckListItemResponse struct {
	DeckResponse
	AudienceHuman        *string        `json:"audience_human"`
	ModifiedAt           string         `json:"modified_at"`
	Remarks              int            `json:"remarks"`
	ToReview             int            `json:"to_review"`
	VersionMax           int            `json:"version_max"`
	HumanState           deckHumanState `json:"human_state"`
	PreviewAttachmentIDs []int64        `json:"preview_attachment_ids"`
	Excerpt              string         `json:"excerpt"`
	HasImages            bool           `json:"has_images"`
	HasText              bool           `json:"has_text"`
	HasFiles             bool           `json:"has_files"`
}

type deckListResponse struct {
	Items      []deckListItemResponse `json:"items"`
	Total      int                    `json:"total"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}

// deckDetailResponse is one deck read, with the aggregates only the detail screen
// asks for. Feedback and refs stay absent when there is nothing to report.
type deckDetailResponse struct {
	DeckResponse
	ModifiedAt    string                  `json:"modified_at"`
	GlobalRemarks []remarkResponse        `json:"global_remarks"`
	OpenProposals int                     `json:"open_proposals"`
	ToReview      int                     `json:"to_review"`
	HumanState    deckHumanState          `json:"human_state"`
	Feedback      *deckFeedbackLookup     `json:"feedback,omitempty"`
	Refs          *httpx.TextRefsResponse `json:"refs,omitempty"`
}

type deckReadyResponse struct {
	Deck   DeckResponse `json:"deck"`
	Round  int          `json:"round"`
	Blocks int          `json:"blocks"`
	Files  int          `json:"files"`
}

// deckVisitResponse is the outcome of recording a deck visit. News is always
// null on this route.
type deckVisitResponse struct {
	OK     bool                `json:"ok"`
	SeenAt string              `json:"seen_at"`
	News   *httpx.DeckNewsJSON `json:"news"`
}

// applyDeckListPreview copies the deck preview onto a list row, keeping an empty
// attachment list rather than a null one.
func applyDeckListPreview(item *deckListItemResponse, p DeckPreview) {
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

// deckLifecycleResponse is a deck returned by an archive, pin or audience gesture,
// with the agents the gesture woke.
type deckLifecycleResponse struct {
	DeckResponse
	Woken []string `json:"woken"`
}

// deckAttachResponse is the outcome of attaching a deck to another thread.
type deckAttachResponse struct {
	DocumentID          int64                    `json:"document_id"`
	DeckID              int64                    `json:"deck_id"`
	Title               string                   `json:"title"`
	OriginThreadID      int64                    `json:"origin_thread_id"`
	TargetThreadID      int64                    `json:"target_thread_id"`
	AccessMode          domain.DeckAccessMode    `json:"access_mode"`
	EffectiveAccessMode domain.DeckAccessMode    `json:"effective_access_mode"`
	Audience            domain.DocumentAudience  `json:"audience"`
	Already             bool                     `json:"already"`
	MessageID           int64                    `json:"message_id"`
	AttachedThreads     []DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount       int                      `json:"attached_count"`
}

type deckDetachResponse struct {
	DocumentID     int64  `json:"document_id"`
	DeckID         int64  `json:"deck_id"`
	Title          string `json:"title"`
	OriginThreadID int64  `json:"origin_thread_id"`
	TargetThreadID int64  `json:"target_thread_id"`
	Detached       bool   `json:"detached"`
	MessageID      int64  `json:"message_id"`
}

type deckThreadsResponse struct {
	DocumentID      int64                    `json:"document_id"`
	OriginThreadID  int64                    `json:"origin_thread_id"`
	Threads         []DeckThreadLinkResponse `json:"threads"`
	AttachedThreads []DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount   int                      `json:"attached_count"`
}

type deckAccessModeResponse struct {
	DocumentID          int64                 `json:"document_id"`
	DeckID              int64                 `json:"deck_id"`
	Title               string                `json:"title"`
	OriginThreadID      int64                 `json:"origin_thread_id"`
	TargetThreadID      int64                 `json:"target_thread_id"`
	AccessMode          domain.DeckAccessMode `json:"access_mode"`
	EffectiveAccessMode domain.DeckAccessMode `json:"effective_access_mode"`
	Changed             bool                  `json:"changed"`
	MessageID           int64                 `json:"message_id"`
}
