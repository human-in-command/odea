package content

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type parsedProposalRequest struct {
	threadID    int64
	blockID     int64
	operation   string
	versionBase int
	content     *string
	caption     *string
	reason      *string
}

// parseBlockProposalPath reads the path before the body, as the public route always did.
func (h *Handler) parseBlockProposalPath(writer http.ResponseWriter, request *http.Request) (int64, int64, bool) {
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return 0, 0, false
	}
	blockID, err := httpx.ParsePositiveID(request.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return 0, 0, false
	}
	return threadID, blockID, true
}

func (h *Handler) handleCreateBlockProposal(writer http.ResponseWriter, request *http.Request) {
	threadID, blockID, ok := h.parseBlockProposalPath(writer, request)
	if !ok {
		return
	}
	var body proposeBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	versionBase := body.VersionBase
	if versionBase <= 0 && body.Version > 0 {
		versionBase = body.Version
	}
	operation := strings.TrimSpace(body.Operation)
	if operation == "" {
		if body.Archive {
			operation = "archive"
		} else {
			operation = "edit"
		}
	}
	h.createBlockProposal(writer, request, parsedProposalRequest{
		threadID:    threadID,
		blockID:     blockID,
		operation:   operation,
		versionBase: versionBase,
		content:     body.Content,
		caption:     body.Caption,
		reason:      body.Reason,
	})
}

func (h *Handler) handleUICreateBlockProposal(writer http.ResponseWriter, request *http.Request) {
	threadID, blockID, ok := h.parseBlockProposalPath(writer, request)
	if !ok {
		return
	}
	var body uiProposeBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	operation := "edit"
	if body.Archive {
		operation = "archive"
	}
	h.createBlockProposal(writer, request, parsedProposalRequest{
		threadID:    threadID,
		blockID:     blockID,
		operation:   operation,
		versionBase: body.Version,
		content:     body.Content,
		caption:     body.Caption,
		reason:      body.Reason,
	})
}

func (h *Handler) createBlockProposal(writer http.ResponseWriter, request *http.Request, req parsedProposalRequest) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, blockID := req.threadID, req.blockID
	applyImmediately := actor.Kind == domain.ActorOperator && strings.HasPrefix(request.URL.Path, "/api/v3/ui/") && h.deps.DBReady
	prop, propID, woken, err := h.deps.Content.SubmitBlockProposal(request.Context(), actor, contentapp.SubmitBlockProposalInput{
		ThreadID:         threadID,
		BlockID:          blockID,
		Operation:        req.operation,
		Content:          req.content,
		Caption:          req.caption,
		Reason:           req.reason,
		VersionBase:      req.versionBase,
		ApplyImmediately: applyImmediately,
		LoadThread:       h.LoadThreadForDeckAction,
		LookupActor:      h.LookupDeckActor,
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if applyImmediately {
		h.writeBlockCorrectedResponse(writer, request, actor, threadID, blockID, propID, woken)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, proposalCreateResponse{
		Proposal: ProposalToJSON(prop),
		Woken:    woken,
	})
}

func (h *Handler) handleListBlockProposals(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	list, err := h.deps.Content.ListBlockProposals(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.maskProposalsForViewer(r.Context(), actor.UserID, list)
	items := make([]ProposalResponse, 0, len(list))
	for _, p := range list {
		items = append(items, ProposalToJSON(p))
	}
	httpx.WriteJSON(w, http.StatusOK, proposalListResponse{Items: items, Total: len(items)})
}

func (h *Handler) maskProposalsForViewer(ctx context.Context, viewerUserID int64, list []domain.BlockProposal) {
	if len(list) == 0 {
		return
	}
	ptrs := make([]*domain.ActorIdentity, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i].Author)
	}
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, viewerUserID, ptrs...)
}

func (h *Handler) loadProposalJSON(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (proposalDetailResponse, error) {
	if h.deps.Content == nil {
		return proposalDetailResponse{}, fmt.Errorf("content service not configured")
	}
	rec, err := h.deps.Content.GetProposalDetail(ctx, actor, threadID, proposalID)
	if err != nil {
		return proposalDetailResponse{}, err
	}
	return ProposalDetailToJSON(rec.Proposal, rec.BlockVersion, rec.DeciderName, proposalDiff(rec.Proposal, rec.BlockType, rec.BaseContent, rec.BaseCaption)), nil
}

func (h *Handler) handleGetProposal(w http.ResponseWriter, r *http.Request) {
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
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, false); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) handleRejectProposal(w http.ResponseWriter, r *http.Request) {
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
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body rejectBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	reasonPtr, ref := domain.ValidateProposalDecisionReason(body.Reason)
	if ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	woken, err := h.deps.Content.RejectBlockProposal(r.Context(), actor, threadID, proposalID, actorAgentID, actorSessionID, reasonPtr)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	propJSON, err := h.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalDecisionResponse{
		Proposal: propJSON,
		Woken:    woken,
	})
}

func (h *Handler) handleWithdrawProposal(w http.ResponseWriter, r *http.Request) {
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
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Content.WithdrawBlockProposal(r.Context(), threadID, proposalID, actorAgentID, actorSessionID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	propJSON, err := h.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalWithdrawResponse{Proposal: propJSON})
}
