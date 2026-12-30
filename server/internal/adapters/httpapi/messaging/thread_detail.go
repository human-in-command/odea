package messaging

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// threadDetailIDs are the agents and sessions a thread refers to: its creator,
// its mandate holder, its participants and step authors.
func threadDetailIDs(th domain.ThreadDetail, steps []domain.ThreadStep) (agentIDs, sessionIDs []int64) {
	agentIDSet := map[int64]struct{}{}
	sessionIDSet := map[int64]struct{}{}
	if th.CreatedBy > 0 {
		agentIDSet[th.CreatedBy] = struct{}{}
	}
	if th.CreatedSession != nil && *th.CreatedSession > 0 {
		sessionIDSet[*th.CreatedSession] = struct{}{}
	}
	if th.MandateHolder != nil && *th.MandateHolder > 0 {
		agentIDSet[*th.MandateHolder] = struct{}{}
	}
	if th.MandateSession != nil && *th.MandateSession > 0 {
		sessionIDSet[*th.MandateSession] = struct{}{}
	}
	for _, p := range th.Participants {
		if p.AgentID > 0 {
			agentIDSet[p.AgentID] = struct{}{}
		}
		if p.SessionID != nil && *p.SessionID > 0 {
			sessionIDSet[*p.SessionID] = struct{}{}
		}
	}
	for _, step := range steps {
		if step.AddedBy > 0 {
			agentIDSet[step.AddedBy] = struct{}{}
		}
	}
	return httpx.Int64Keys(agentIDSet), httpx.Int64Keys(sessionIDSet)
}

// identityWithSession renders an agent for the viewer with the code and role
// of the session it acts through.
func identityWithSession(viewerUserID int64, ident httpx.AgentIdentityRow, sessionID *int64, sessMap map[int64]httpx.SessionRuntimeRow) *httpx.AgentIdentityResponse {
	if sessionID != nil {
		ident.SessionID = sessionID
		if si, ok := sessMap[*sessionID]; ok {
			if si.Code != "" {
				c := si.Code
				ident.SessionCode = &c
			}
			if si.Role != "" {
				r := si.Role
				ident.SessionRole = &r
			}
		}
	}
	return httpx.AgentIdentityToJSONForViewer(ident, viewerUserID)
}

// buildThreadDetailJSON renders a thread for the viewer: its participants, guests,
// wakeups, decisions, invitations, goal, mandate and context.
func (h *Handler) buildThreadDetailJSON(ctx context.Context, actor domain.Actor, th domain.ThreadDetail) (threadDetailResponse, error) {
	now := h.deps.Clock.Now().UTC()
	rawSteps, err := h.loadThreadSteps(ctx, th.ID)
	if err != nil {
		return threadDetailResponse{}, err
	}
	agentIDs, sessionIDs := threadDetailIDs(th, rawSteps)
	agentsMap, sessMap := h.reads().LookupAgentIdentities(ctx, actor.UserID, agentIDs, sessionIDs)
	// One grouped read for the whole thread (#895).
	deliveryStates := h.reads().LoadAnswerReadings(ctx, sessionIDs)
	var teamsMap map[int64]threadTeamMeta
	var teamAvailRefs map[int64]string
	if th.Scope == "team" && th.TeamID != nil && *th.TeamID > 0 {
		teamsMap = h.lookupThreadTeams(ctx, []int64{*th.TeamID})
		teamAvailRefs = h.reads().LookupAgentAvailabilityRefs(ctx, *th.TeamID, agentIDs)
		for id, ref := range teamAvailRefs {
			if row, ok := agentsMap[id]; ok {
				row.PublicRef = ref
				agentsMap[id] = row
			}
		}
	}

	var createdByObj *httpx.AgentIdentityResponse
	if ident, ok := agentsMap[th.CreatedBy]; ok {
		createdByObj = identityWithSession(actor.UserID, ident, th.CreatedSession, sessMap)
	}

	humanAgentID, humanName, err := h.loadDetailHuman(ctx, actor.UserID)
	if err != nil {
		return threadDetailResponse{}, err
	}
	guests := h.loadThreadGuests(ctx, th.ID, now)
	activeWakeups, endedWakeups := h.loadThreadWakeups(ctx, actor, th.ID, agentsMap)

	sortedParts := sortedThreadParticipants(th.Participants, agentsMap)
	partOwnerIDs := participantOwnerIDs(sortedParts, agentsMap)
	b := &detailParticipantsBuilder{
		actor:                 actor,
		now:                   now,
		th:                    th,
		agentsMap:             agentsMap,
		sessMap:               sessMap,
		deliveryStates:        deliveryStates,
		levelOverridesByOwner: h.reads().LoadUserLevelOverridesByOwners(ctx, partOwnerIDs),
		levelChoicesByOwner:   h.reads().LoadUserLevelModelChoicesByOwners(ctx, partOwnerIDs),
		requestedLevels:       h.requestedSessionLevels(ctx, sessionIDs),
		hibernatedBySession:   h.loadHibernatedHandoffs(ctx, sessionIDs),
		teamAvailRefs:         teamAvailRefs,
		humanAgentID:          humanAgentID,
	}
	parts, meParticipant, callerMe, humanPartIDs := b.participants(sortedParts)
	h.addHumanPresence(ctx, actor.UserID, th.ID, now, parts, humanPartIDs)

	var teamVis *string
	if th.Scope == "team" && th.TeamVisibility != "" {
		teamVis = httpx.PtrOf(th.TeamVisibility)
	}
	goal := h.threadGoalState(ctx, th, now)
	mandateHolderObj := threadMandateHolder(actor.UserID, th, agentsMap, sessMap)
	decisionsList, decisionsTotal := h.queryRecentThreadRegister(ctx, actor, th.ID)
	goalReviewedBy := httpx.MaskFromRows(actor.UserID, agentsMap)(th.GoalReviewedBy)
	pendingInvites := h.loadPendingInvites(ctx, actor, th.ID, agentsMap)

	accessEditable := th.State == "open"
	detail := threadDetailResponse{
		Access:             domain.ThreadAccess(normalizeAccessV3(th.Access)),
		AccessEditable:     accessEditable,
		AccessReason:       threadAccessReason(accessEditable),
		ArchivedAt:         httpx.NullableTimeStr(th.ArchivedAt),
		ClosedAt:           httpx.NullableTimeStr(th.ClosedAt),
		ClosedBy:           httpx.NullableStrPtr(threadClosedByForViewer(actor.UserID, th, agentsMap)),
		ClosedByCreator:    threadClosedByCreator(th, agentsMap),
		ClosedReason:       (*domain.ThreadClosedReason)(httpx.NullableStrPtr(th.ClosedReason)),
		Conclusion:         httpx.NullableStrPtr(th.Conclusion),
		CreatedAt:          th.CreatedAt.UTC().Format(time.RFC3339Nano),
		CreatedBy:          createdByObj,
		CreatedByMe:        threadCreatedByViewer(actor.UserID, th, agentsMap),
		Decisions:          decisionsList,
		DecisionsTotal:     decisionsTotal,
		EndedWakeups:       endedWakeups,
		Goal:               httpx.NullableStrPtr(th.Goal),
		GoalDate:           goal.date,
		GoalMessagesSince:  goal.messagesSince,
		GoalReminders:      goal.reminders,
		GoalReviewedAt:     httpx.NullableTimeStr(goal.reviewedAt),
		GoalReviewedBy:     httpx.NullableStrPtr(goalReviewedBy),
		GoalStale:          goal.stale,
		Guests:             guests,
		HumanName:          httpx.NullableStrPtr(humanName),
		ID:                 th.ID,
		LastActivityAt:     th.LastActivityAt.UTC().Format(time.RFC3339Nano),
		LastMessageID:      th.LastMessageID,
		Mandate:            threadDetailMandateResponse{Holder: mandateHolderObj, Mode: domain.ThreadMandateMode(threadMandateMode(th)), Since: httpx.NullableTimeStr(th.MandateSince)},
		Me:                 callerMe,
		MeParticipant:      meParticipant,
		Participants:       parts,
		PendingInvitations: pendingInvites,
		PendingInvites:     pendingInvites,
		RefersTo:           th.RefersTo,
		ReopenedAt:         httpx.NullableTimeStr(th.ReopenedAt),
		Scope:              th.Scope,
		State:              domain.ThreadState(th.State),
		Steps:              renderThreadStepsView(actor.UserID, rawSteps, agentsMap, threadHasWorkingSession(th.State, parts), now),
		Subject:            th.Subject,
		Team:               threadTeamJSON(th.Scope, th.TeamID, teamsMap),
		TeamVisibility:     teamVis,
		Tier:               domain.ThreadTier(computeThreadTier(th.LastActivityAt, now)),
		Tints:              h.loadThreadTints(ctx, actor.UserID, th, sessionIDs, b.tintRepos),
		Type:               domain.ThreadType(th.Type),
		VisibleTo:          h.loadThreadVisibleTo(ctx, th),
		Wakeups:            activeWakeups,
	}
	setThreadDetailContext(&detail, h.reads().LoadThreadContexts(ctx, actor.UserID, []int64{th.ID})[th.ID])
	return detail, nil
}

// setThreadDetailContext fills the context fields of a thread: the same five
// keys, with the same non-nil defaults, as threadContextJSON.
func setThreadDetailContext(d *threadDetailResponse, c httpx.ThreadContext) {
	d.Spaces = httpx.NonNilStrings(c.Spaces.Keys)
	d.AllSpaces = c.Spaces.AllSpaces
	d.ContextProjects = httpx.NonNilStrings(c.Projects)
	d.AwaitsMe = c.AwaitsMe
	d.MyWakeup = c.MyWakeup
	d.Unread = c.Unread
}

// threadCreatedByViewer tells whether the viewer created the thread: they own
// it, or own the agent that created it.
func threadCreatedByViewer(viewerUserID int64, th domain.ThreadDetail, agentsMap map[int64]httpx.AgentIdentityRow) bool {
	creatorOwnerUserID := agentsMap[th.CreatedBy].OwnerUserID
	return viewerUserID > 0 && ((th.OwnerUserID != nil && *th.OwnerUserID == viewerUserID) ||
		(creatorOwnerUserID > 0 && creatorOwnerUserID == viewerUserID))
}

// threadClosedByCreator tells whether the thread was closed by its creator;
// null while it is open or when either handle is unknown.
func threadClosedByCreator(th domain.ThreadDetail, agentsMap map[int64]httpx.AgentIdentityRow) *bool {
	if th.State == "open" || th.ClosedByHandle == "" {
		return nil
	}
	creatorHandle := agentsMap[th.CreatedBy].Handle
	if creatorHandle == "" {
		return nil
	}
	return httpx.PtrOf(strings.EqualFold(th.ClosedByHandle, creatorHandle))
}

func (h *Handler) requestedSessionLevels(ctx context.Context, sessionIDs []int64) map[int64]string {
	if len(sessionIDs) == 0 {
		return make(map[int64]string)
	}
	return h.deps.RequestedSessionLevels(ctx, sessionIDs)
}

// threadClosedByForViewer is who closed the thread; a foreign agent shows its public name.
func threadClosedByForViewer(viewerUserID int64, th domain.ThreadDetail, agentsMap map[int64]httpx.AgentIdentityRow) string {
	closedBy := th.ClosedByHandle
	if closedBy != "" && th.ClosedBy != nil {
		if cIdent, ok := agentsMap[*th.ClosedBy]; ok && httpx.IsForeignOwner(viewerUserID, cIdent.OwnerUserID) && !httpx.IsHumanAgentType(cIdent.AgentType) {
			closedBy = cIdent.PublicNameForForeign()
		}
	}
	return closedBy
}

// threadGoal is the review state of a thread's goal.
type threadGoal struct {
	reviewedAt    *time.Time
	date          *string
	messagesSince int
	reminders     int
	stale         bool
}

// threadGoalState reads whether the thread's goal is stale: when it was last
// reviewed, how many messages came since and, once stale, how often the pilot
// was reminded.
func (h *Handler) threadGoalState(ctx context.Context, th domain.ThreadDetail, now time.Time) threadGoal {
	g := threadGoal{reviewedAt: domain.GoalReviewedAt(th.Goal, th.GoalReviewedAt, th.CreatedAt)}
	if g.reviewedAt == nil {
		return g
	}
	g.date = httpx.PtrOf(domain.GoalShortDate(g.reviewedAt))
	if h.deps.Messaging != nil {
		if n, err := h.deps.Messaging.CountGoalMessagesSince(ctx, th.ID, *g.reviewedAt); err == nil { // best effort: the goal is then not flagged stale
			g.messagesSince = n
		}
	}
	g.stale = domain.GoalIsStale(th.Goal, g.reviewedAt, g.messagesSince, now)
	if g.stale && h.deps.Messaging != nil {
		n, err := h.deps.Messaging.CountGoalRemindersSince(ctx, th.ID, *g.reviewedAt)
		if err != nil && h.deps.Logger != nil {
			h.deps.Logger.Warn("goal reminders not counted", slog.Int64("thread_id", th.ID), slog.Any("error", err))
		}
		g.reminders = n
	}
	return g
}

// threadMandateMode is the mandate mode of a thread, floating by default.
func threadMandateMode(th domain.ThreadDetail) string {
	if th.MandateMode == "" {
		return "floating"
	}
	return th.MandateMode
}

// threadMandateHolder renders the agent that holds the thread's mandate.
func threadMandateHolder(viewerUserID int64, th domain.ThreadDetail, agentsMap map[int64]httpx.AgentIdentityRow, sessMap map[int64]httpx.SessionRuntimeRow) *httpx.AgentIdentityResponse {
	if th.MandateHolder == nil || *th.MandateHolder <= 0 {
		return nil
	}
	ident, ok := agentsMap[*th.MandateHolder]
	if !ok {
		return nil
	}
	return identityWithSession(viewerUserID, ident, th.MandateSession, sessMap)
}

// threadAccessReason says why the access of a thread cannot be edited.
func threadAccessReason(editable bool) *string {
	if editable {
		return nil
	}
	return httpx.PtrOf("Thread is not open.")
}
