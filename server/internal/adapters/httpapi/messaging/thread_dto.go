package messaging

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) threadToJSONForViewer(ctx context.Context, d domain.ThreadDetail, viewerUserID int64) threadJSON {
	agentIDs := make([]int64, 0, len(d.Participants)+2)
	if d.CreatedBy > 0 {
		agentIDs = append(agentIDs, d.CreatedBy)
	}
	if d.ClosedBy != nil && *d.ClosedBy > 0 {
		agentIDs = append(agentIDs, *d.ClosedBy)
	}
	for _, p := range d.Participants {
		if p.AgentID > 0 {
			agentIDs = append(agentIDs, p.AgentID)
		}
	}
	agentsMap, _ := h.reads().LookupAgentIdentities(ctx, viewerUserID, agentIDs, nil)
	var teamAvailRefs map[int64]string
	if d.TeamID != nil && *d.TeamID > 0 {
		teamAvailRefs = h.reads().LookupAgentAvailabilityRefs(ctx, *d.TeamID, agentIDs)
	}
	parts := make([]httpx.ParticipantJSON, 0, len(d.Participants))
	for _, p := range d.Participants {
		parts = append(parts, httpx.ParticipantToJSONWithIdentity(p, viewerUserID, agentsMap, teamAvailRefs))
	}
	createdBy := foreignHandleName(agentsMap, viewerUserID, d.CreatedBy, d.CreatedByHandle)
	closedBy := d.ClosedByHandle
	if closedBy != "" && d.ClosedBy != nil {
		closedBy = foreignHandleName(agentsMap, viewerUserID, *d.ClosedBy, closedBy)
	}
	reviewedAt := domain.GoalReviewedAt(d.Goal, d.GoalReviewedAt, d.CreatedAt)
	goalDate, goalMsgsSince, goalStale := h.threadGoalReviewFields(ctx, d, reviewedAt)
	return threadJSON{
		ID:                d.ID,
		Type:              domain.ThreadType(d.Type),
		Subject:           d.Subject,
		Goal:              httpx.NullableStrPtr(d.Goal),
		GoalStale:         goalStale,
		GoalDate:          goalDate,
		GoalReviewedAt:    httpx.NullableTimeStr(reviewedAt),
		GoalReviewedBy:    httpx.NullableStrPtr(httpx.MaskFromRows(viewerUserID, agentsMap)(d.GoalReviewedBy)),
		GoalMessagesSince: goalMsgsSince,
		State:             domain.ThreadState(d.State),
		Scope:             d.Scope,
		Access:            domain.ThreadAccess(d.Access),
		TeamVisibility:    d.TeamVisibility,
		CreatedBy:         createdBy,
		CreatedAt:         d.CreatedAt.UTC().Format(time.RFC3339Nano),
		LastMessageID:     d.LastMessageID,
		LastActivityAt:    d.LastActivityAt.UTC().Format(time.RFC3339Nano),
		ClosedAt:          httpx.NullableTimeStr(d.ClosedAt),
		ClosedBy:          httpx.NullableStrPtr(closedBy),
		ClosedReason:      (*domain.ThreadClosedReason)(httpx.NullableStrPtr(d.ClosedReason)),
		Conclusion:        httpx.NullableStrPtr(d.Conclusion),
		ReopenedAt:        httpx.NullableTimeStr(d.ReopenedAt),
		ArchivedAt:        httpx.NullableTimeStr(d.ArchivedAt),
		RefersTo:          d.RefersTo,
		Participants:      parts,
		Reminders:         conductRemindersToJSON(d.Reminders),
		SessionRedirects:  domainRedirectsToV3(d.SessionRedirects),
	}
}

func domainRedirectsToV3(list []domain.SessionRedirect) []apiv3.SessionRedirect {
	if len(list) == 0 {
		return nil
	}
	out := make([]apiv3.SessionRedirect, len(list))
	for i, r := range list {
		out[i] = apiv3.SessionRedirect{
			FromCode: r.FromCode,
			ToCode:   r.ToCode,
		}
	}
	return out
}

func foreignHandleName(agentsMap map[int64]httpx.AgentIdentityRow, viewerUserID, agentID int64, handle string) string {
	if agentID <= 0 {
		return handle
	}
	if ident, ok := agentsMap[agentID]; ok && httpx.IsForeignOwner(viewerUserID, ident.OwnerUserID) && !httpx.IsHumanAgentType(ident.AgentType) && !httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		return ident.PublicNameForForeign()
	}
	return handle
}

func (h *Handler) threadGoalReviewFields(ctx context.Context, d domain.ThreadDetail, reviewedAt *time.Time) (*string, int, bool) {
	var goalDate *string
	goalMsgsSince := 0
	goalStale := false
	if reviewedAt != nil {
		goalDate = httpx.PtrOf(domain.GoalShortDate(reviewedAt))
		if h.deps.Messaging != nil {
			if n, err := h.deps.Messaging.CountGoalMessagesSince(ctx, d.ID, *reviewedAt); err == nil { // best effort: the goal is then not flagged stale
				goalMsgsSince = n
			}
		}
		now := time.Now().UTC()
		if h.deps.Clock != nil {
			now = h.deps.Clock.Now().UTC()
		}
		goalStale = domain.GoalIsStale(d.Goal, reviewedAt, goalMsgsSince, now)
	}
	return goalDate, goalMsgsSince, goalStale
}

func (h *Handler) participantToJSONForViewer(ctx context.Context, p domain.ThreadParticipant, viewerUserID, teamID int64) httpx.ParticipantJSON {
	var agentsMap map[int64]httpx.AgentIdentityRow
	var teamAvailRefs map[int64]string
	if httpx.IsForeignOwner(viewerUserID, p.OwnerUserID) && !httpx.IsHumanAgentType(p.AgentType) && p.AgentID > 0 {
		agentsMap, _ = h.reads().LookupAgentIdentities(ctx, viewerUserID, []int64{p.AgentID}, nil)
		if teamID > 0 {
			teamAvailRefs = h.reads().LookupAgentAvailabilityRefs(ctx, teamID, []int64{p.AgentID})
		}
	}
	return httpx.ParticipantToJSONWithIdentity(p, viewerUserID, agentsMap, teamAvailRefs)
}

func formatOptionalWakeupTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func seatStrings(seats []domain.SeatKey) []string {
	if len(seats) == 0 {
		return nil
	}
	out := make([]string, len(seats))
	for i, s := range seats {
		out[i] = string(s)
	}
	return out
}

func wakeupToJSON(w domain.Wakeup, now time.Time, loc *time.Location) wakeupJSON {
	pres := buildWakeupPresentation(now, w.FirstFireAt, w.EndsAt, w.IntervalSeconds, w.Days, w.NextFireAt, w.FinishedAt, loc)
	return wakeupJSON{
		ID:              w.ID,
		ThreadID:        w.ThreadID,
		Number:          w.Number,
		Body:            w.Body,
		FirstFireAt:     w.FirstFireAt.UTC().Format(time.RFC3339Nano),
		FirstAtTime:     w.FirstFireAt.UTC().Format(time.RFC3339Nano),
		IntervalSeconds: w.IntervalSeconds,
		Days:            httpx.NullableStrPtr(w.Days),
		EndsAt:          formatOptionalWakeupTime(w.EndsAt),
		NextFireAt:      httpx.NullableTimeStr(w.NextFireAt),
		NextAt:          httpx.NullableTimeStr(w.NextFireAt),
		NextLabel:       pres.NextLabel,
		FireCount:       w.FireCount,
		Times:           w.FireCount,
		MaxTimes:        pres.MaxTimes,
		MaxFires:        pres.MaxTimes,
		Cadence:         pres.Cadence,
		EndLabel:        pres.EndLabel,
		FinishedLabel:   pres.FinishedLabel,
		LastFiredAt:     httpx.NullableTimeStr(w.LastFiredAt),
		LastAtTime:      httpx.NullableTimeStr(w.LastFiredAt),
		SetBy:           httpx.NullableStrPtr(w.SetByHandle()),
		WithdrawnBy:     httpx.NullableStrPtr(w.WithdrawnByHandle()),
		SetAt:           w.SetAt.UTC().Format(time.RFC3339Nano),
		SetOn:           w.SetAt.UTC().Format(time.RFC3339Nano),
		State:           domain.WakeupState(w.State),
		EndReason:       httpx.NullableStrPtr(w.EndReason),
		FinishedAt:      httpx.NullableTimeStr(w.FinishedAt),
		Seats:           seatStrings(w.TargetSeats),
		Self:            w.TargetLineageID != nil,
		Paused:          w.IsPaused(),
		PausedAt:        httpx.NullableTimeStr(w.PausedAt),
		MissedDueAt:     httpx.NullableTimeStr(w.MissedDueAt),
	}
}

func (h *Handler) lookupMessageIdentities(ctx context.Context, viewerUserID int64, msgs []domain.Message) (map[int64]httpx.AgentIdentityRow, map[int64]httpx.SessionRuntimeRow) {
	if len(msgs) == 0 {
		return nil, nil
	}
	agentSet, sessSet, handlesByThread, bareByThread := collectMessageIdentityIDs(msgs)
	h.addSystemMessageRefAgents(ctx, handlesByThread, bareByThread, agentSet)
	agentIDs := make([]int64, 0, len(agentSet))
	for id := range agentSet {
		agentIDs = append(agentIDs, id)
	}
	sessIDs := make([]int64, 0, len(sessSet))
	for id := range sessSet {
		sessIDs = append(sessIDs, id)
	}
	return h.reads().LookupAgentIdentities(ctx, viewerUserID, agentIDs, sessIDs)
}

func collectMessageIdentityIDs(msgs []domain.Message) (map[int64]struct{}, map[int64]struct{}, map[int64][]string, map[int64][]string) {
	agentSet := make(map[int64]struct{})
	sessSet := make(map[int64]struct{})
	handlesByThread := make(map[int64][]string)
	bareByThread := make(map[int64][]string)
	for _, m := range msgs {
		if m.AuthorAgent != nil && *m.AuthorAgent > 0 {
			agentSet[*m.AuthorAgent] = struct{}{}
		}
		if m.AuthorSession != nil && *m.AuthorSession > 0 {
			sessSet[*m.AuthorSession] = struct{}{}
		}
		if m.CausedByAgent != nil && *m.CausedByAgent > 0 {
			agentSet[*m.CausedByAgent] = struct{}{}
		}
		if m.CausedBySession != nil && *m.CausedBySession > 0 {
			sessSet[*m.CausedBySession] = struct{}{}
		}
		collectSystemMessageRefs(m, agentSet, sessSet, handlesByThread, bareByThread)
		for _, rs := range m.RequestStatuses {
			if rs.AgentID > 0 {
				agentSet[rs.AgentID] = struct{}{}
			}
		}
		for _, rx := range m.Reactions {
			if rx.AgentID > 0 {
				agentSet[rx.AgentID] = struct{}{}
			}
		}
	}
	return agentSet, sessSet, handlesByThread, bareByThread
}

func collectSystemMessageRefs(m domain.Message, agentSet, sessSet map[int64]struct{}, handlesByThread, bareByThread map[int64][]string) {
	if m.Kind != domain.MessageKindSystem {
		return
	}
	refs := domain.ExtractSystemEventAgentRefs(m.EventData, m.Content)
	for _, id := range refs.AgentIDs {
		agentSet[id] = struct{}{}
	}
	for _, speaker := range domain.EntryLineSpeakers(m.EventData) {
		if speaker.SessionID > 0 {
			sessSet[speaker.SessionID] = struct{}{}
		}
	}
	if m.ThreadID > 0 {
		if len(refs.Handles) > 0 {
			handlesByThread[m.ThreadID] = append(handlesByThread[m.ThreadID], refs.Handles...)
		}
		if len(refs.BareNames) > 0 {
			bareByThread[m.ThreadID] = append(bareByThread[m.ThreadID], refs.BareNames...)
		}
	}
}

func (h *Handler) addSystemMessageRefAgents(ctx context.Context, handlesByThread, bareByThread map[int64][]string, agentSet map[int64]struct{}) {
	tidsSeen := make(map[int64]struct{})
	for tid := range handlesByThread {
		tidsSeen[tid] = struct{}{}
	}
	for tid := range bareByThread {
		tidsSeen[tid] = struct{}{}
	}
	for tid := range tidsSeen {
		for _, id := range h.reads().ResolveThreadAgentIDsByRefs(ctx, tid, handlesByThread[tid], bareByThread[tid]) {
			agentSet[id] = struct{}{}
		}
	}
}

func reactionResultToJSON(res messagingapp.ReactionResult) reactionResultJSON {
	action := "unchanged"
	if res.Changed {
		if res.Set {
			action = "added"
		} else {
			action = "removed"
		}
	}
	return reactionResultJSON{
		ThreadID:  res.ThreadID,
		MessageID: res.MessageID,
		Emoji:     res.Emoji,
		Label:     httpx.ReactionLabelForEmoji(res.Emoji),
		Set:       res.Set,
		Change:    res.Changed,
		Changed:   res.Changed,
		Action:    action,
		Notified:  false,
		Reactions: httpx.ReactionGroupsToJSON(res.Groups),
	}
}

type threadJSON = apiv3.Thread

type recipientStatusJSON = apiv3.RecipientStatus

type conductReminderJSON = apiv3.ConductReminder

type reactionResultJSON = apiv3.ReactionResult

type joinThreadPayload = apiv3.JoinThreadResponse

type leaveThreadPayload = apiv3.LeaveThreadResponse

type removeParticipantPayload = apiv3.RemoveParticipantResponse

type sendBreadcrumbPayload = apiv3.SendBreadcrumbResponse

type withdrawalJSON = apiv3.Withdrawal

type withdrawPayload = apiv3.WithdrawRequestResponse

type announcementTakenJSON = apiv3.AnnouncementTaken

type takeAnnouncementPayload = apiv3.TakeAnnouncementResponse

type announcementReleasedJSON = apiv3.AnnouncementReleased

type releaseAnnouncementPayload = apiv3.ReleaseAnnouncementResponse

type listThreadsPayload = apiv3.ThreadListResponse

type threadThresholdsJSON = apiv3.ThreadThresholds

type pendingParticipantJSON = apiv3.PendingParticipant

type invitePendingPayload = apiv3.InvitePendingResponse

type inviteOfflinePayload = apiv3.InviteOfflineResponse

type inviteAddedPayload = apiv3.InviteAddedResponse
