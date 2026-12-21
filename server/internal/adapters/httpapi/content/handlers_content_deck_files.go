package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// deckFileLineResponse is the thread message that reports the file.
type deckFileLineResponse struct {
	Grouped bool  `json:"grouped"`
	ID      int64 `json:"id"`
}

// deckFileResponse is the answer of a file deposit. Fields follow the sorted JSON
// names, the order the former map encoder used. line is left out when no message
// reported the file.
type deckFileResponse struct {
	Block BlockResponse         `json:"block"`
	Line  *deckFileLineResponse `json:"line,omitempty"`
	Round int                   `json:"round"`
}

func deckFileToJSON(block BlockResponse, round int, msgID int64, grouped bool) deckFileResponse {
	resp := deckFileResponse{Block: block, Round: round}
	if msgID > 0 {
		resp.Line = &deckFileLineResponse{Grouped: grouped, ID: msgID}
	}
	return resp
}

// loadDeckForFileDeposit loads the thread and the deck a file is deposited in,
// and checks the deck can take it.
func (h *Handler) loadDeckForFileDeposit(ctx context.Context, actor domain.Actor, threadID, deckID int64) (domain.ThreadSummary, domain.Deck, error) {
	th, err := h.LoadThreadForDeckAction(ctx, actor, threadID, true)
	if err != nil {
		return domain.ThreadSummary{}, domain.Deck{}, err
	}
	deck, err := h.deps.Content.GetDeck(ctx, actor, threadID, deckID, false)
	if err != nil {
		return domain.ThreadSummary{}, domain.Deck{}, err
	}
	if deck.ArchivedAt != nil {
		return domain.ThreadSummary{}, domain.Deck{}, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if err := h.deps.Content.CanEditDeckInThread(ctx, actor, deck); err != nil {
		return domain.ThreadSummary{}, domain.Deck{}, err
	}
	return th, deck, nil
}

func (h *Handler) handleDepositDeckFile(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	th, deck, err := h.loadDeckForFileDeposit(r.Context(), actor, threadID, deckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	// Settled before the upload: a refused panel leaves no orphan file behind.
	req, err := parseDeckFileRequest(r, deck)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	uploadIn, err := extractAttachmentUpload(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	uploadIn.SkipCarrierMessage = true
	defer uploadIn.Close()
	att, err := h.deps.Content.UploadAttachment(r.Context(), actor, threadID, uploadIn)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	caption, err := queryDeckFileCaption(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	placed, err := h.deps.Content.DepositDeckFile(r.Context(), contentapp.DepositDeckFileInput{
		Actor:         actor,
		Thread:        th,
		ThreadID:      threadID,
		Deck:          deck,
		AgentID:       actorAgentID,
		SessionID:     actorSessionID,
		WhoName:       whoName,
		AttachmentID:  att.ID,
		Choices:       req.choices,
		StoredChoices: req.storedChoices,
		After:         req.after,
		Beside:        req.beside,
		PanelID:       req.panelID,
		Caption:       caption,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Content.RefreshDeckNature(r.Context(), deck.ID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if placed.MsgID > 0 {
		h.deps.PublishThreadMessageWakeup(r.Context(), threadID, placed.MsgID, domain.MessageKindSystem)
	}

	blkJSON, err := h.loadBlockJSON(r.Context(), actor, threadID, placed.BlockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, deckFileToJSON(blkJSON, placed.Round, placed.MsgID, placed.Grouped))
}
