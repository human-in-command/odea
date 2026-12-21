package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleCreateBlockProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Operation   string  `json:"operation"`
		Content     *string `json:"content"`
		Caption     *string `json:"caption"`
		Archive     bool    `json:"archive"`
		Reason      *string `json:"reason"`
		VersionBase int     `json:"version_base"`
		Version     int     `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	versionBase := body.VersionBase
	if versionBase <= 0 && body.Version > 0 {
		versionBase = body.Version
	}
	op := strings.TrimSpace(body.Operation)
	if op == "" {
		if body.Archive {
			op = "archive"
		} else {
			op = "edit"
		}
	}

	// Operator UI corrections apply immediately as an accepted proposal.
	if actor.Kind == domain.ActorOperator && strings.HasPrefix(r.URL.Path, "/api/v3/ui/") && rt.deps.DBReady {
		rt.handleUICorrectBlock(w, r, actor, threadID, blockID, op, versionBase, body.Content, body.Caption, body.Reason)
		return
	}

	prop, err := rt.deps.Content.CreateBlockProposal(r.Context(), actor, threadID, blockID, app.CreateBlockProposalInput{
		Operation:   op,
		Content:     body.Content,
		Caption:     body.Caption,
		Reason:      body.Reason,
		VersionBase: versionBase,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, proposalCreateResponse{
		Proposal: proposalToJSON(prop),
		Woken: rt.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockProposal(who, prop.ID, bid, threadID, subject)
		}),
	})
}

func (rt *Router) handleListBlockProposals(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	list, err := rt.deps.Content.ListBlockProposals(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	rt.maskProposalsForViewer(r.Context(), actor.UserID, list)
	items := make([]proposalResponse, 0, len(list))
	for _, p := range list {
		items = append(items, proposalToJSON(p))
	}
	httpx.WriteJSON(w, http.StatusOK, proposalListResponse{Items: items, Total: len(items)})
}

func (rt *Router) maskProposalsForViewer(ctx context.Context, viewerUserID int64, list []domain.BlockProposal) {
	if len(list) == 0 {
		return
	}
	ptrs := make([]*domain.ActorIdentity, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i].Author)
	}
	rt.maskActorIdentitiesForViewer(ctx, viewerUserID, ptrs...)
}

func (rt *Router) loadProposalJSON(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (proposalDetailResponse, error) {
	if rt.deps.Content == nil {
		return proposalDetailResponse{}, fmt.Errorf("content service not configured")
	}
	rec, err := rt.deps.Content.GetProposalDetail(ctx, actor, threadID, proposalID)
	if err != nil {
		return proposalDetailResponse{}, err
	}
	return proposalDetailToJSON(rec.Proposal, rec.BlockVersion, rec.DeciderName, proposalDiff(rec.Proposal, rec.BlockType, rec.BaseContent, rec.BaseCaption)), nil
}

func (rt *Router) handleGetProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, false); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	out, err := rt.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (rt *Router) handleRejectProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Reason *string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	}
	var reasonPtr *string
	if body.Reason != nil {
		s := strings.TrimSpace(*body.Reason)
		if len(s) > 500 {
			httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Rejection reason cannot exceed 500 characters.", "Shorten the reason."))
			return
		}
		if s != "" {
			reasonPtr = &s
		}
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.deps.Content.RejectBlockProposal(r.Context(), actor, threadID, proposalID, actorAgentID, actorSessionID, reasonPtr); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	propJSON, err := rt.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalDecisionResponse{
		Proposal: propJSON,
		Woken:    rt.warnProposer(r.Context(), actor, threadID, proposalID, false),
	})
}

func (rt *Router) handleWithdrawProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.deps.Content.WithdrawBlockProposal(r.Context(), threadID, proposalID, actorAgentID, actorSessionID); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	propJSON, err := rt.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalWithdrawResponse{Proposal: propJSON})
}
