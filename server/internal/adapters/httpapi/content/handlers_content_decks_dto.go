package content

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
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
		ptrs = append(ptrs, &b.Author, &b.Owner, &b.UpdatedByActor, &b.Claim.Writer)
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
type deckChoiceResponse = httpx.DeckChoiceResponse

// DeckThreadLinkResponse is one thread the deck is attached to, besides its origin.
type DeckThreadLinkResponse = httpx.DeckThreadLinkResponse

// DeckResponse aliases apiv3.DeckResponse.
type DeckResponse = apiv3.DeckResponse

type deckRoundResponse = apiv3.DeckRoundResponse

func deckChoicesToJSON(choices []domain.DeckChoice) []deckChoiceResponse {
	out := make([]deckChoiceResponse, 0, len(choices))
	for _, c := range choices {
		out = append(out, deckChoiceResponse{
			Key:     c.Key,
			Label:   c.Label,
			Default: domain.IsDefaultDeckChoice(c),
			Resume:  c.Resume || c.Key == "a_refaire" || c.Key == "to_redo",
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
		Question:               d.Question,
		Turn:                   domain.DeckTurnNone,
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

var DeckThreadLinksToJSON = httpx.DeckThreadLinksToJSON

type deckHumanState = apiv3.DocumentHumanState

type deckListItemResponse = apiv3.DeckListItemResponse

type deckListResponse = apiv3.DeckListResponse

// deckDetailResponse is one deck read, with the aggregates only the detail screen
// asks for. Feedback and refs stay absent when there is nothing to report.
type deckDetailResponse = apiv3.DeckDetailResponse

type uiDeckDetailResponse = apiv3.UIDeckDetailResponse

type deckReadyResponse = apiv3.DeckReadyResponse

type deckWrittenResponse = apiv3.DeckWrittenResponse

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

type deckLifecycleResponse = apiv3.DeckLifecycleResponse

type deckAttachResponse = apiv3.DeckAttachResponse

type deckDetachResponse = apiv3.DeckDetachResponse

type deckThreadsResponse = apiv3.DeckThreadsResponse

type deckAccessModeResponse = apiv3.DeckAccessModeResponse

// deckResponse is the deck wire shape with its computed turn, as the caller reads it.
func (h *Handler) deckResponse(ctx context.Context, actor domain.Actor, threadID int64, d domain.Deck, includeBlocks bool) (DeckResponse, error) {
	for i := range d.Blocks {
		httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, actor.UserID, &d.Blocks[i].Claim.Writer)
	}
	out := DeckToJSON(d, includeBlocks)
	turn, err := h.deps.Content.DeckTurn(ctx, actor, threadID, d, includeBlocks)
	if err != nil {
		return DeckResponse{}, err
	}
	out.Turn = turn
	return out, nil
}
