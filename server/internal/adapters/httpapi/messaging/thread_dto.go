package messaging

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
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
	}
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
			if n, err := h.deps.Messaging.CountGoalMessagesSince(ctx, d.ID, *reviewedAt); err == nil {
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
		EndsAt:          w.EndsAt.UTC().Format(time.RFC3339Nano),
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
		SetAt:           w.SetAt.UTC().Format(time.RFC3339Nano),
		SetOn:           w.SetAt.UTC().Format(time.RFC3339Nano),
		State:           domain.WakeupState(w.State),
		EndReason:       httpx.NullableStrPtr(w.EndReason),
		FinishedAt:      httpx.NullableTimeStr(w.FinishedAt),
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

type threadJSON struct {
	ID                int64                      `json:"id"`
	Type              domain.ThreadType          `json:"type"`
	Subject           string                     `json:"subject"`
	Goal              *string                    `json:"goal"`
	GoalStale         bool                       `json:"goal_stale"`
	GoalDate          *string                    `json:"goal_date"`
	GoalReviewedAt    *string                    `json:"goal_reviewed_at"`
	GoalReviewedBy    *string                    `json:"goal_reviewed_by"`
	GoalMessagesSince int                        `json:"goal_messages_since"`
	State             domain.ThreadState         `json:"state"`
	Scope             string                     `json:"scope"`
	Access            domain.ThreadAccess        `json:"access"`
	TeamVisibility    string                     `json:"team_visibility"`
	CreatedBy         string                     `json:"created_by"`
	CreatedAt         string                     `json:"created_at"`
	LastMessageID     *int64                     `json:"last_message_id"`
	LastActivityAt    string                     `json:"last_activity_at"`
	ClosedAt          *string                    `json:"closed_at"`
	ClosedBy          *string                    `json:"closed_by"`
	ClosedReason      *domain.ThreadClosedReason `json:"closed_reason"`
	Conclusion        *string                    `json:"conclusion"`
	ReopenedAt        *string                    `json:"reopened_at"`
	ArchivedAt        *string                    `json:"archived_at"`
	RefersTo          *int64                     `json:"refers_to"`
	Participants      []httpx.ParticipantJSON    `json:"participants"`
	Hint              *string                    `json:"hint,omitempty"`
}

type recipientStatusJSON struct {
	Handle            string              `json:"handle"`
	SessionCode       *string             `json:"session_code"`
	State             domain.SessionState `json:"state"`
	Live              bool                `json:"live"`
	Line              string              `json:"line"`
	SessionsOpen      int                 `json:"sessions_open"`
	SessionsListening int                 `json:"sessions_listening"`
	LastSeenAt        *string             `json:"last_seen_at"`
}

type conductReminderJSON struct {
	Rule string `json:"rule"`
	Line string `json:"line"`
}

type reactionResultJSON struct {
	ThreadID  int64                     `json:"thread_id"`
	MessageID int64                     `json:"message_id"`
	Emoji     string                    `json:"emoji"`
	Label     string                    `json:"label"`
	Set       bool                      `json:"set"`
	Change    bool                      `json:"change"`
	Changed   bool                      `json:"changed"`
	Action    string                    `json:"action"`
	Notified  bool                      `json:"notified"`
	Reactions []httpx.ReactionGroupJSON `json:"reactions"`
}

type joinThreadPayload struct {
	OK          bool                  `json:"ok"`
	ThreadID    int64                 `json:"thread_id"`
	Added       bool                  `json:"added"`
	Participant httpx.ParticipantJSON `json:"participant"`
}

type leaveThreadPayload struct {
	ThreadID        int64   `json:"thread_id"`
	Removed         string  `json:"removed"`
	Reason          *string `json:"reason"`
	SystemMessageID int64   `json:"system_message_id"`
}

type removeParticipantPayload struct {
	ThreadID        int64  `json:"thread_id"`
	Removed         string `json:"removed"`
	SystemMessageID int64  `json:"system_message_id"`
}

type sendBreadcrumbPayload struct {
	ID        int64                 `json:"id"`
	Kind      domain.BreadcrumbKind `json:"kind"`
	Line      string                `json:"line"`
	ThreadID  *int64                `json:"thread_id"`
	To        string                `json:"to"`
	CreatedAt string                `json:"created_at"`
}

type withdrawalJSON struct {
	Reason      string `json:"reason"`
	WithdrawnAt string `json:"withdrawn_at"`
	WithdrawnBy string `json:"withdrawn_by"`
}

type withdrawPayload struct {
	RequestID       int64          `json:"request_id"`
	ThreadID        int64          `json:"thread_id"`
	Withdrawal      withdrawalJSON `json:"withdrawal"`
	SystemMessageID int64          `json:"system_message_id"`
}

type announcementTakenJSON struct {
	State     domain.AnnouncementState   `json:"state"`
	TakenBy   string                     `json:"taken_by"`
	TakenAt   string                     `json:"taken_at"`
	Team      httpx.AnnouncementTeamJSON `json:"team"`
	SessionID *int64                     `json:"session_id"`
	Mine      bool                       `json:"mine"`
}

type takeAnnouncementPayload struct {
	RequestID       int64                 `json:"request_id"`
	ThreadID        int64                 `json:"thread_id"`
	LiaisonThreadID *int64                `json:"liaison_thread_id"`
	Announcement    announcementTakenJSON `json:"announcement"`
}

type announcementReleasedJSON struct {
	State      domain.AnnouncementState   `json:"state"`
	ReleasedAt *string                    `json:"released_at"`
	Team       httpx.AnnouncementTeamJSON `json:"team"`
	Mine       bool                       `json:"mine"`
}

type releaseAnnouncementPayload struct {
	RequestID    int64                    `json:"request_id"`
	ThreadID     int64                    `json:"thread_id"`
	Announcement announcementReleasedJSON `json:"announcement"`
}

type listThreadsPayload struct {
	Items      []threadListItemResponse `json:"items"`
	Total      *int                     `json:"total"`
	HasMore    bool                     `json:"has_more"`
	NextCursor *string                  `json:"next_cursor"`
	Thresholds threadThresholdsJSON     `json:"thresholds"`
}

type threadThresholdsJSON struct {
	ThreadActiveMin int `json:"thread_active_min"`
	ThreadIdleMin   int `json:"thread_idle_min"`
}

type pendingParticipantJSON struct {
	Name             string  `json:"name"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
}

type invitePendingPayload struct {
	Pending           bool                   `json:"pending"`
	PendingInvitation bool                   `json:"pending_invitation"`
	Status            domain.InviteStatus    `json:"status"`
	InviteID          int64                  `json:"invite_id"`
	ThreadID          int64                  `json:"thread_id"`
	Participant       pendingParticipantJSON `json:"participant"`
	Message           string                 `json:"message"`
}

type inviteOfflinePayload struct {
	Added             bool                `json:"added"`
	PendingInvitation bool                `json:"pending_invitation"`
	Status            domain.InviteStatus `json:"status"`
	InvitationID      int64               `json:"invitation_id"`
	ThreadID          int64               `json:"thread_id"`
	ExpiresAt         string              `json:"expires_at"`
	Warning           string              `json:"warning"`
	Thread            threadJSON          `json:"thread"`
}

type inviteAddedPayload struct {
	Added       bool                  `json:"added"`
	ThreadID    int64                 `json:"thread_id"`
	Participant httpx.ParticipantJSON `json:"participant"`
	Thread      threadJSON            `json:"thread"`
	Warning     string                `json:"warning,omitempty"`
}
