package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type deckFileLineResponse = apiv3.DeckFileLineResponse

type deckFileResponse = apiv3.DeckFileResponse

func deckFileToJSON(block BlockResponse, round int, msgID int64, grouped bool) deckFileResponse {
	resp := deckFileResponse{Block: block, Round: round, Warnings: []domain.DeckWarning{}}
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
	if err := h.deps.Content.CanEditDeckInThread(ctx, actor, threadID, deck); err != nil {
		return domain.ThreadSummary{}, domain.Deck{}, err
	}
	return th, deck, nil
}

func (h *Handler) publishSystemLine(ctx context.Context, threadID, messageID int64) {
	h.deps.PublishThreadMessageWakeup(ctx, threadID, messageID, domain.MessageKindSystem)
}

// deckFileDeposit is a panel file deposit whose request is settled: the thread,
// the deck, the actor and the placement are all checked before the upload is read.
type deckFileDeposit struct {
	actor          domain.Actor
	threadID       int64
	thread         domain.ThreadSummary
	deck           domain.Deck
	actorAgentID   int64
	actorSessionID *int64
	whoName        string
	req            deckFileRequest
}

// settleDeckFileDeposit checks the panel request. Each route calls it before reading
// its upload, so a refused request never reads (or stores) the file.
func (h *Handler) settleDeckFileDeposit(writer http.ResponseWriter, request *http.Request) (deckFileDeposit, bool) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if h.deps.Content == nil {
		httpx.WriteError(writer, request, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return deckFileDeposit{}, false
	}
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckFileDeposit{}, false
	}
	deckID, err := httpx.ParsePositiveID(request.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckFileDeposit{}, false
	}
	thread, deck, err := h.loadDeckForFileDeposit(request.Context(), actor, threadID, deckID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckFileDeposit{}, false
	}
	actorAgentID, actorSessionID, whoName, err := h.LookupDeckActor(request.Context(), actor)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckFileDeposit{}, false
	}
	req, err := parseDeckFileRequest(request, deck)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckFileDeposit{}, false
	}
	return deckFileDeposit{
		actor:          actor,
		threadID:       threadID,
		thread:         thread,
		deck:           deck,
		actorAgentID:   actorAgentID,
		actorSessionID: actorSessionID,
		whoName:        whoName,
		req:            req,
	}, true
}

func (h *Handler) handleDepositDeckFile(w http.ResponseWriter, r *http.Request) {
	deposit, ok := h.settleDeckFileDeposit(w, r)
	if !ok {
		return
	}
	uploadIn, err := extractAttachmentUpload(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	defer uploadIn.Close()
	h.finishDeckFileDeposit(w, r, deposit, uploadIn)
}

func (h *Handler) handleUIDepositDeckFile(writer http.ResponseWriter, request *http.Request) {
	deposit, ok := h.settleDeckFileDeposit(writer, request)
	if !ok {
		return
	}
	uploadIn, err := extractUIAttachmentUpload(writer, request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	defer uploadIn.Close()
	h.finishDeckFileDeposit(writer, request, deposit, uploadIn)
}

func (h *Handler) finishDeckFileDeposit(writer http.ResponseWriter, request *http.Request, deposit deckFileDeposit, uploadIn contentapp.UploadAttachmentInput) {
	actor, threadID, thread, deck := deposit.actor, deposit.threadID, deposit.thread, deposit.deck
	actorAgentID, actorSessionID, whoName, req := deposit.actorAgentID, deposit.actorSessionID, deposit.whoName, deposit.req
	caption, err := queryDeckFileCaption(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}

	var writerWarnings []domain.DeckWarning
	placed, err := h.deps.Content.AddDeckFile(request.Context(), contentapp.AddDeckFileInput{
		Upload:  uploadIn,
		Publish: h.publishSystemLine,
		Place: contentapp.DepositDeckFileInput{
			Actor:         actor,
			Thread:        thread,
			ThreadID:      threadID,
			Deck:          deck,
			AgentID:       actorAgentID,
			SessionID:     actorSessionID,
			WhoName:       whoName,
			Choices:       req.choices,
			StoredChoices: req.storedChoices,
			After:         req.after,
			Beside:        req.beside,
			PanelID:       req.panelID,
			Caption:       caption,
			Keep:          req.keep,

			OnOtherWriter: h.collectWriterWarning(request.Context(), actor, &writerWarnings),
		},
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}

	blkJSON, err := h.loadBlockJSON(request.Context(), actor, threadID, placed.BlockID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	warnings, seesNow, err := h.deckWriteFeedback(request.Context(), actor, threadID, blkJSON.DeckID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	resp := deckFileToJSON(blkJSON, placed.Round, placed.MsgID, placed.Grouped)
	resp.HumanSeesChangeNow = seesNow
	resp.Warnings = append(warnings, writerWarnings...)
	httpx.WriteJSON(writer, http.StatusCreated, resp)
}
