package messaging

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
)

func (h *Handler) handleJoinThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Messaging.JoinThread(r.Context(), actor, threadID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, joinThreadPayload{
		OK:          true,
		ThreadID:    threadID,
		Added:       res.Added,
		Participant: h.participantToJSONForViewer(r.Context(), res.Participant, actor.UserID, 0),
	})
}

func (h *Handler) handleLeaveThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Messaging.LeaveThread(r.Context(), actor, threadID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, leaveThreadPayload{
		ThreadID:        res.ThreadID,
		Removed:         res.RemovedHandle,
		Reason:          httpx.NullableStrPtr(res.Reason),
		SystemMessageID: res.SystemMessageID,
	})
}

func (h *Handler) handleRemoveParticipant(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Agent       string `json:"agent"`
		Participant string `json:"participant"`
		Address     string `json:"address"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	ref := strings.TrimSpace(body.Agent)
	if ref == "" {
		ref = strings.TrimSpace(body.Participant)
	}
	if ref == "" {
		ref = strings.TrimSpace(body.Address)
	}
	res, err := h.deps.Messaging.RemoveParticipant(r.Context(), actor, threadID, ref)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	removedVal := h.reads().MaskAgentHandleForViewer(r.Context(), actor.UserID, res.RemovedAgentID, res.RemovedHandle)
	httpx.WriteJSON(w, http.StatusOK, removeParticipantPayload{
		ThreadID:        res.ThreadID,
		Removed:         removedVal,
		SystemMessageID: res.SystemMessageID,
	})
}

func (h *Handler) handleTakeAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if actor.Kind == domain.ActorOperator && actor.AgentID <= 0 && h.deps.DBReady {
		humanAgentID, _, err := h.deps.EnsureHumanAgent(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		actor.AgentID = humanAgentID
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.TakeAnnouncement(r.Context(), actor, messageID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, takeAnnouncementPayload{
		RequestID:       res.MessageID,
		ThreadID:        res.ThreadID,
		LiaisonThreadID: res.LiaisonThreadID,
		Announcement: announcementTakenJSON{
			State:     "taken",
			TakenBy:   res.AgentHandle,
			TakenAt:   res.TakenAt.UTC().Format(time.RFC3339Nano),
			Team:      httpx.AnnouncementTeamJSON{ID: res.TeamID, Name: res.TeamName},
			SessionID: res.SessionID,
			Mine:      true,
		},
	})
}

func (h *Handler) handleReleaseAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if actor.Kind == domain.ActorOperator && actor.AgentID <= 0 && h.deps.DBReady {
		humanAgentID, _, err := h.deps.EnsureHumanAgent(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		actor.AgentID = humanAgentID
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.ReleaseAnnouncement(r.Context(), actor, messageID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, releaseAnnouncementPayload{
		RequestID: res.MessageID,
		ThreadID:  res.ThreadID,
		Announcement: announcementReleasedJSON{
			State:      "open",
			ReleasedAt: httpx.NullableTimeStr(res.ReleasedAt),
			Team:       httpx.AnnouncementTeamJSON{ID: res.TeamID, Name: res.TeamName},
			Mine:       false,
		},
	})
}

func (h *Handler) handleCreateThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		Subject      string            `json:"subject"`
		Goal         string            `json:"goal"`
		Participants []string          `json:"participants"`
		Roles        map[string]string `json:"roles"`
		Models       map[string]string `json:"models"`
		Access       string            `json:"access"`
		TeamID       *int64            `json:"team_id"`
		RefersTo     *int64            `json:"refers_to"`
		HumanQuote   string            `json:"human_quote"`
		DocIDs       []int64           `json:"doc_ids"`
		DocReadOnly  bool              `json:"doc_readonly"`
		ReadOnly     bool              `json:"readonly"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	detail, err := h.deps.Messaging.CreateThread(r.Context(), actor, messagingapp.CreateThreadInput{
		Subject:      body.Subject,
		Goal:         body.Goal,
		Participants: body.Participants,
		Access:       body.Access,
		TeamID:       body.TeamID,
		RefersTo:     body.RefersTo,
		HumanQuote:   body.HumanQuote,
		DocIDs:       body.DocIDs,
		DocReadOnly:  body.DocReadOnly || body.ReadOnly,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := h.threadToJSONForViewer(r.Context(), detail, actor.UserID)
	if hint := DetectVolatileGoalHint(detail.Goal); hint != "" {
		resp.Hint = &hint
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

func (h *Handler) handleListThreads(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	defer func() { timer.LogRouteIfSlow(h.deps.Logger, "GET /api/v3/threads", httpx.ThreadsSlowThreshold) }()
	actor, _ := httpx.ActorFromContext(r.Context())
	q := r.URL.Query()
	limit, err := httpx.ParseOptionalInt(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	afterID, err := httpx.ParseOptionalCursor(q.Get("after"), "after")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	beforeID, err := httpx.ParseOptionalCursor(q.Get("before"), "before")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	stateFilter := q.Get("state")
	if stateFilter == "" {
		stateFilter = q.Get("status")
	}
	if stateFilter == "all" {
		stateFilter = ""
	}
	viewFilter := q.Get("view")
	if viewFilter == "" {
		viewFilter = q.Get("vue")
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in := messagingapp.ListThreadsInput{
		State:    stateFilter,
		View:     viewFilter,
		Limit:    limit,
		AfterID:  afterID,
		BeforeID: beforeID,
	}
	var page messagingapp.ThreadPage
	var contexts map[int64]httpx.ThreadContext
	var total *int
	if contextMode == domain.SpaceKeyAll {
		page, err = h.deps.Messaging.ListThreads(r.Context(), actor, in)
		total = &page.Total
	} else {
		// Filtered: the exact total needs the context of every thread the list covers, so it
		// is computed once per read of the list, on its first page (no cursor); later pages
		// leave it null and the client keeps the first page's.
		page, contexts, total, err = h.listThreadsForContext(r.Context(), actor, in, contextMode, afterID, beforeID)
	}
	timer.Mark("list_threads")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := h.buildThreadListItemsJSON(r.Context(), actor, page.Items, contexts)
	timer.Mark("build_items")
	httpx.WriteJSON(w, http.StatusOK, listThreadsPayload{
		Items:      items,
		Total:      total,
		HasMore:    page.HasMore,
		NextCursor: httpx.NullableStrPtr(page.NextCursor),
		Thresholds: threadThresholdsJSON{
			ThreadActiveMin: 10,
			ThreadIdleMin:   60,
		},
	})
}

func (h *Handler) handleGetThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	detail, err := h.deps.Messaging.GetThread(r.Context(), actor, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.buildThreadDetailJSON(r.Context(), actor, detail))
}

func (h *Handler) listThreadsForContext(ctx context.Context, actor domain.Actor, in messagingapp.ListThreadsInput, contextMode string, afterID, beforeID int64) (messagingapp.ThreadPage, map[int64]httpx.ThreadContext, *int, error) {
	var known map[int64]httpx.ThreadContext
	var total *int
	if afterID == 0 && beforeID == 0 {
		ids, err := h.deps.Messaging.ListThreadIDs(ctx, actor, in)
		if err != nil {
			return messagingapp.ThreadPage{}, nil, nil, err
		}
		known = h.reads().LoadThreadContexts(ctx, actor.UserID, ids)
		visible := 0
		for _, id := range ids {
			if domain.SpaceSetVisible(known[id].Spaces, contextMode) {
				visible++
			}
		}
		total = &visible
	}
	page, contexts, err := h.listThreadsInContext(ctx, actor, in, contextMode, known)
	if err != nil {
		return messagingapp.ThreadPage{}, nil, nil, err
	}
	return page, contexts, total, nil
}

func (h *Handler) handleInviteParticipant(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Agent       string `json:"agent"`
		Participant string `json:"participant"`
		Address     string `json:"address"`
		History     *bool  `json:"history"`
		Reason      string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	ref := strings.TrimSpace(body.Agent)
	if ref == "" {
		ref = strings.TrimSpace(body.Participant)
	}
	if ref == "" {
		ref = strings.TrimSpace(body.Address)
	}
	history := true
	if body.History != nil {
		history = *body.History
	}

	res, err := h.deps.Messaging.InviteParticipant(r.Context(), actor, messagingapp.InviteParticipantInput{
		ThreadID: threadID,
		AgentRef: ref,
		History:  history,
		Reason:   strings.TrimSpace(body.Reason),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Pending && res.PendingInvite != nil {
		targetDisplay, pubSrc := h.invitePendingDisplay(r.Context(), actor, res.PendingInvite)
		httpx.WriteJSON(w, http.StatusAccepted, invitePendingPayload{
			Pending:           true,
			PendingInvitation: true,
			Status:            domain.InviteStatusPendingOwnerApproval,
			InviteID:          res.PendingInvite.ID,
			ThreadID:          threadID,
			Participant: pendingParticipantJSON{
				Name:             targetDisplay,
				PublicNameSource: pubSrc,
			},
			Message: fmt.Sprintf("Pending owner approval from %s for %s.", res.PendingInvite.OwnerName, targetDisplay),
		})
		return
	}
	if res.Offline {
		httpx.WriteJSON(w, http.StatusAccepted, inviteOfflinePayload{
			Added:             false,
			PendingInvitation: true,
			Status:            domain.InviteStatusWaitingForSession,
			InvitationID:      res.OfflineInvitationID,
			ThreadID:          threadID,
			ExpiresAt:         res.OfflineExpiresAt.UTC().Format(time.RFC3339),
			Warning:           h.inviteOfflineWarning(r.Context(), actor, res),
			Thread:            h.threadToJSONForViewer(r.Context(), res.Thread, actor.UserID),
		})
		return
	}
	status := http.StatusOK
	if res.Added {
		status = http.StatusCreated
	}
	var teamID int64
	if res.Thread.TeamID != nil {
		teamID = *res.Thread.TeamID
	}
	out := inviteAddedPayload{
		Added:       res.Added,
		ThreadID:    threadID,
		Participant: h.participantToJSONForViewer(r.Context(), res.Participant, actor.UserID, teamID),
		Thread:      h.threadToJSONForViewer(r.Context(), res.Thread, actor.UserID),
	}
	if res.Warning != "" {
		out.Warning = res.Warning
	}
	httpx.WriteJSON(w, status, out)
}

func (h *Handler) invitePendingDisplay(ctx context.Context, actor domain.Actor, invite *domain.PendingAgentInvite) (string, *string) {
	targetDisplay := invite.TargetAgentName
	var pubSrc *string
	if httpx.IsForeignOwner(actor.UserID, invite.OwnerUserID) {
		if pubNames := h.reads().ResolvePublicAgentNames(ctx, []int64{invite.TargetAgentID}, nil); len(pubNames) > 0 {
			if pn, ok := pubNames[invite.TargetAgentID]; ok {
				targetDisplay = pn.Name
				src := pn.Source
				pubSrc = &src
			}
		}
		if pubSrc == nil {
			pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: invite.OwnerName,
			})
			targetDisplay = pn.Name
			src := pn.Source
			pubSrc = &src
		}
	}
	return targetDisplay, pubSrc
}

func (h *Handler) inviteOfflineWarning(ctx context.Context, actor domain.Actor, res messagingapp.InviteParticipantResult) string {
	warning := res.Warning
	if res.OfflineTargetAgentID > 0 && res.OfflineTargetHandle != "" {
		maskedTarget := h.reads().MaskAgentHandleForViewer(ctx, actor.UserID, res.OfflineTargetAgentID, res.OfflineTargetHandle)
		if maskedTarget != res.OfflineTargetHandle {
			warning = strings.ReplaceAll(warning, res.OfflineTargetHandle, maskedTarget)
		}
	}
	return warning
}

func (h *Handler) handleCloseThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Conclusion string `json:"conclusion"`
		Confirm    bool   `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	detail, err := h.deps.Messaging.CloseThread(r.Context(), actor, messagingapp.CloseThreadInput{
		ThreadID:   threadID,
		Conclusion: body.Conclusion,
		Confirm:    body.Confirm,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.threadToJSONForViewer(r.Context(), detail, actor.UserID))
}

func (h *Handler) handleReopenThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	detail, err := h.deps.Messaging.ReopenThread(r.Context(), actor, messagingapp.ReopenThreadInput{
		ThreadID: threadID,
		Reason:   body.Reason,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.threadToJSONForViewer(r.Context(), detail, actor.UserID))
}
