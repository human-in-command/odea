package httpapi

import (
	"context"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// detailParticipantsBuilder renders the participants of a thread from what was
// loaded around it.
type detailParticipantsBuilder struct {
	actor                 domain.Actor
	now                   time.Time
	th                    domain.ThreadDetail
	agentsMap             map[int64]httpx.AgentIdentityRow
	sessMap               map[int64]httpx.SessionRuntimeRow
	deliveryStates        map[int64]domain.DeliverySessionState
	levelOverridesByOwner map[int64][]domain.UserLevelOverride
	levelChoicesByOwner   map[int64][]domain.LevelModelChoice
	requestedLevels       map[int64]string
	hibernatedBySession   map[int64]threadHandoffResponse
	teamAvailRefs         map[int64]string
	tintSlots             map[string]int
	humanAgentID          int64
}

// detailSessionFields are the fields of a participant that come from its session.
type detailSessionFields struct {
	code, role     *string
	endedAt        *string
	capabilities   *httpx.SessionCapabilitiesSummaryJSON
	metrics        httpx.SessionMetricsView
	model, effort  *string
	level          *string
	requestedLevel *string
	warningCode    *string
	state          *domain.SessionState
	answer         *httpx.SessionAnswerView
	activity       *httpx.SessionActivityView
	inTurn         *bool
	presence       threadDetailPresence
	presenceNote   *string
	presenceAt     *string
}

// sortedThreadParticipants orders the participants by handle, then by id.
func sortedThreadParticipants(parts []domain.ThreadParticipant, agentsMap map[int64]httpx.AgentIdentityRow) []domain.ThreadParticipant {
	sorted := make([]domain.ThreadParticipant, len(parts))
	copy(sorted, parts)
	sort.Slice(sorted, func(i, j int) bool {
		hi := httpx.ParticipantHandleV3(sorted[i], agentsMap)
		hj := httpx.ParticipantHandleV3(sorted[j], agentsMap)
		if hi != hj {
			return hi < hj
		}
		return sorted[i].ID < sorted[j].ID
	})
	return sorted
}

// participantOwnerIDs lists the owners of the participants.
func participantOwnerIDs(parts []domain.ThreadParticipant, agentsMap map[int64]httpx.AgentIdentityRow) []int64 {
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		oid := agentsMap[p.AgentID].OwnerUserID
		if oid == 0 {
			oid = p.OwnerUserID
		}
		if oid > 0 {
			ids = append(ids, oid)
		}
	}
	return ids
}

// participants renders the participants (the gateways left out) and tells
// whether the viewer is one of them and, for a session, how it takes part.
func (b *detailParticipantsBuilder) participants(sorted []domain.ThreadParticipant) (parts []threadDetailParticipantResponse, meParticipant bool, callerMe threadCallerResponse, humanPartIDs []int64) {
	parts = make([]threadDetailParticipantResponse, 0, len(sorted))
	callerExactSessionMatch := false
	for _, p := range sorted {
		if b.humanAgentID > 0 && p.AgentID == b.humanAgentID {
			meParticipant = true
		}
		if b.actor.Kind == domain.ActorSession && b.actor.AgentID == p.AgentID &&
			(p.SessionID == nil || *p.SessionID == b.actor.SessionID) {
			meParticipant = true
			isExact := p.SessionID != nil && *p.SessionID == b.actor.SessionID
			if isExact || !callerExactSessionMatch {
				callerMe = threadCallerResponse{Participant: true, ReadsFrom: httpx.PtrOf(p.ReadsFrom), Role: httpx.PtrOf(domain.ParticipantRole(p.Role))}
				if isExact {
					callerExactSessionMatch = true
				}
			}
		}
		resp, ok := b.participant(p)
		if !ok {
			continue
		}
		if resp.UserID != nil {
			humanPartIDs = append(humanPartIDs, *resp.UserID)
		}
		parts = append(parts, resp)
	}
	return parts, meParticipant, callerMe, humanPartIDs
}

// participant renders one participant for the viewer; false for a gateway.
func (b *detailParticipantsBuilder) participant(p domain.ThreadParticipant) (threadDetailParticipantResponse, bool) {
	ident := b.agentsMap[p.AgentID]
	handle := ident.Handle
	if handle == "" {
		handle = p.Handle()
	}
	if httpx.IsGatewayParticipant(p.AgentType, p.MachineName, handle) || httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, handle) {
		return threadDetailParticipantResponse{}, false
	}
	repo := ident.Repo
	if repo == "" {
		repo = "aucun"
	}
	sess := b.sessionFields(p, ident)
	addedBy := b.addedBy(p)
	partName := ident.Name
	if partName == "" {
		partName = p.AgentName
	}
	partOwnerID := ident.OwnerUserID
	if partOwnerID == 0 {
		partOwnerID = p.OwnerUserID
	}
	isHumanPart := httpx.IsHumanAgentType(ident.AgentType) || httpx.IsHumanAgentType(p.AgentType)
	isForeign := httpx.IsForeignOwner(b.actor.UserID, partOwnerID)
	foreignAgent := isForeign && !isHumanPart
	var level *domain.CognitiveLevel
	if sess.level != nil {
		l := domain.CognitiveLevel(*sess.level)
		level = &l
	}
	resp := threadDetailParticipantResponse{
		Activity:       sess.activity,
		AddedBy:        addedBy,
		AgentType:      httpx.FormatAgentTypeV3(p.AgentType),
		Answer:         sess.answer,
		Capabilities:   sess.capabilities,
		Effort:         sess.effort,
		Handle:         &handle,
		InTurn:         sess.inTurn,
		IsMine:         b.actor.UserID > 0 && partOwnerID == b.actor.UserID,
		JoinedAt:       p.JoinedAt.UTC().Format(time.RFC3339Nano),
		Level:          level,
		Machine:        &p.MachineName,
		Metrics:        sess.metrics,
		Model:          sess.model,
		Name:           partName,
		Presence:       sess.presence,
		PresenceAt:     sess.presenceAt,
		PresenceNote:   sess.presenceNote,
		ReadsFrom:      p.ReadsFrom,
		Repo:           &repo,
		RequestedLevel: sess.requestedLevel,
		Role:           domain.ParticipantRole(p.Role),
		SessionCode:    sess.code,
		SessionEndedAt: sess.endedAt,
		SessionID:      p.SessionID,
		SessionRole:    sess.role,
		State:          sess.state,
		WarningCode:    sess.warningCode,
	}
	if isForeign {
		resp.Machine, resp.Repo = nil, nil
	}
	if foreignAgent {
		b.maskForeign(&resp, ident)
	} else if repo != "aucun" {
		if _, exists := b.tintSlots[repo]; !exists {
			b.tintSlots[repo] = len(b.tintSlots)
		}
	}
	b.applyHandoff(&resp, p, foreignAgent)
	if !foreignAgent {
		b.applyOwnedSession(&resp, p)
	}
	if foreignAgent {
		resp.DisplayName = httpx.PtrOf(resp.Name)
		resp.PublicNameSource = httpx.PtrOf(ident.PublicNameSourceForForeign())
		resp.OwnerDisplayName = ident.OwnerDisplayName
		resp.Ref = httpx.PublicAgentRef(b.teamAvailRefs, p.AgentID)
		resp.External = true
	} else if ident.DisplayName != "" {
		resp.DisplayName = httpx.PtrOf(ident.DisplayName)
	}
	if isHumanPart && partOwnerID > 0 {
		resp.UserID = httpx.PtrOf(partOwnerID)
	}
	return resp, true
}

// applyOwnedSession adds the account of an own participant's session: its tool
// account, provider and account label, each only when set.
func (b *detailParticipantsBuilder) applyOwnedSession(resp *threadDetailParticipantResponse, p domain.ThreadParticipant) {
	if p.SessionID == nil {
		return
	}
	si, ok := b.sessMap[*p.SessionID]
	if !ok {
		return
	}
	if si.ToolAccountID != nil && *si.ToolAccountID > 0 {
		resp.ToolAccountID = httpx.PtrOf(*si.ToolAccountID)
	}
	resp.Provider = strings.TrimSpace(si.Provider)
	resp.AccountLabel = strings.TrimSpace(si.AccountLabel)
}

// maskForeign hides from the viewer what a foreign agent's participant must not
// show: its handle, session code, capabilities, metrics, model, effort,
// level and warning, and its name, replaced by its public one.
func (b *detailParticipantsBuilder) maskForeign(resp *threadDetailParticipantResponse, ident httpx.AgentIdentityRow) {
	resp.Handle = nil
	resp.SessionCode = nil
	resp.PresenceNote = nil
	resp.Capabilities = nil
	resp.Metrics = nil
	resp.Model = nil
	resp.Effort = nil
	resp.Level = nil
	resp.WarningCode = nil
	resp.Name = ident.PublicNameForForeign()
	if resp.AddedBy != nil {
		if cIdent, ok := b.agentsMap[b.th.CreatedBy]; ok && httpx.IsForeignOwner(b.actor.UserID, cIdent.OwnerUserID) && !httpx.IsHumanAgentType(cIdent.AgentType) {
			resp.AddedBy = httpx.PtrOf(cIdent.PublicNameForForeign())
		} else {
			resp.AddedBy = httpx.PtrOf(httpx.MaskSignatureForViewer(*resp.AddedBy, false))
		}
	}
}

// applyHandoff says whether a participant's session is hibernated; a foreign
// agent only shows the state.
func (b *detailParticipantsBuilder) applyHandoff(resp *threadDetailParticipantResponse, p domain.ThreadParticipant, foreignAgent bool) {
	if p.SessionID == nil {
		return
	}
	h, ok := b.hibernatedBySession[*p.SessionID]
	if !ok {
		return
	}
	resp.Hibernated = true
	if foreignAgent {
		resp.Handoff = &threadHandoffResponse{State: "hibernated"}
		return
	}
	resp.Handoff = &h
}

// addedBy is who added a participant: the creator of the thread, unless the
// participant is the creator.
func (b *detailParticipantsBuilder) addedBy(p domain.ThreadParticipant) *string {
	if p.Role == "creator" || b.th.CreatedByHandle == "" {
		return nil
	}
	ab := b.th.CreatedByHandle
	if cIdent, ok := b.agentsMap[b.th.CreatedBy]; ok && httpx.IsForeignOwner(b.actor.UserID, cIdent.OwnerUserID) && !httpx.IsHumanAgentType(cIdent.AgentType) {
		ab = cIdent.PublicNameForForeign()
	}
	return &ab
}

// sessionFields reads what a participant's session says: its code, role, model,
// presence, answer, capabilities, metrics and level.
func (b *detailParticipantsBuilder) sessionFields(p domain.ThreadParticipant, ident httpx.AgentIdentityRow) detailSessionFields {
	var f detailSessionFields
	if p.SessionID == nil {
		return f
	}
	_, hibernated := b.hibernatedBySession[*p.SessionID]
	si, ok := b.sessMap[*p.SessionID]
	if !ok {
		summary := httpx.ParseSessionCapabilitiesSummary(nil, false)
		f.capabilities = &summary
		f.warningCode = httpx.SessionWarningCodePtr(domain.SessionWarningInput{
			Owned:      true,
			Hibernated: hibernated,
		})
		return f
	}
	f.code = httpx.NullableStrPtr(si.Code)
	f.role = httpx.NullableStrPtr(si.Role)
	f.endedAt = httpx.NullableTimeStr(si.EndedAt)
	f.model = si.Model
	f.effort = si.Reasoning
	partOID := ident.OwnerUserID
	if partOID == 0 {
		partOID = p.OwnerUserID
	}
	f.level = httpx.ResolvedSessionLevelPtr(p.AgentType, si.Model, httpx.EffortStringFromVal(si.Reasoning), b.levelChoicesByOwner[partOID], b.levelOverridesByOwner[partOID])
	f.requestedLevel = httpx.NullableStrPtr(b.requestedLevels[*p.SessionID])
	var inTurn *bool
	if si.Presence != nil {
		if si.Presence.Presence != "" {
			f.presence = presenceString(si.Presence.Presence)
		}
		f.presenceNote = httpx.NullableStrPtr(si.Presence.PresenceNote)
		f.presenceAt = httpx.NullableTimeStr(si.Presence.PresenceAt)
		inTurn = si.Presence.InTurn
	}
	answer := httpx.SessionAnswer(b.now, httpx.AnswerInputFor(httpx.SessionLiveStateInput{
		EndedAt: si.EndedAt, Deliverer: si.Deliverer, HeartbeatAt: si.HeartbeatAt,
		LastSeenAt: &si.LastSeenAt, Presence: si.Presence,
		HasDisconnection: si.HasDisconnection, DeliveryBlocked: si.DeliveryBlocked,
		Hibernated: hibernated,
	}, b.deliveryStates[*p.SessionID]))
	f.state = httpx.PtrOf(answer.State)
	f.answer = httpx.SessionAnswerJSON(answer)
	activity, actInTurn := httpx.BuildSessionActivityView(b.now, si.EndedAt, si.Presence, si.Caps)
	f.activity = activity
	f.inTurn = httpx.PtrOf(actInTurn)
	f.metrics = httpx.BuildSessionMetricsView(b.now, httpx.SessionMetricsInput{
		Model:          si.Model,
		AgentType:      si.AgentType,
		ContextUsed:    si.CtxUsed,
		ContextMax:     si.CtxMax,
		Nature:         si.MNature,
		State:          si.MState,
		Reason:         si.MReason,
		MeasuredAt:     si.MMeasuredAt,
		MeasuredFor:    si.MMeasuredFor,
		EndedAt:        si.EndedAt,
		InTurn:         inTurn,
		LastSeenAt:     &si.LastSeenAt,
		DeclaredModels: si.DeclaredModels,
	})
	hasDeliverer := httpx.SessionHasActivePushDeliverer(b.now, si.EndedAt, si.Deliverer, si.DelivererAt, si.HeartbeatAt, si.Presence)
	if si.EndedAt != nil {
		noMap := make(map[string]string, len(httpx.DefaultSessionCapabilityKeys))
		for _, k := range httpx.DefaultSessionCapabilityKeys {
			noMap[k] = "session has ended"
		}
		f.capabilities = &httpx.SessionCapabilitiesSummaryJSON{No: noMap, Yes: []string{}}
	} else {
		summary := httpx.ParseSessionCapabilitiesSummary(si.Caps, hasDeliverer)
		f.capabilities = &summary
	}
	f.warningCode = httpx.SessionWarningCodePtr(domain.SessionWarningInput{
		Owned:        true,
		Ended:        si.EndedAt != nil,
		Hibernated:   hibernated,
		HasDeliverer: hasDeliverer,
	})
	return f
}

// addHumanPresence gives the human participants their presence and the time of
// their last message in the thread.
func (rt *Router) addHumanPresence(ctx context.Context, viewerUserID, threadID int64, now time.Time, parts []threadDetailParticipantResponse, humanPartIDs []int64) {
	if len(humanPartIDs) == 0 {
		return
	}
	pres := rt.reads().PresenceForUsers(ctx, humanPartIDs)
	lastMsgs := rt.reads().LastMessageForUsers(ctx, viewerUserID, humanPartIDs, threadID)
	for i := range parts {
		if parts[i].UserID == nil {
			continue
		}
		uid := *parts[i].UserID
		if p := pres[uid]; p != nil {
			parts[i].Presence = threadDetailUserPresence{p}
		}
		var lmPtr *time.Time
		if at, hasMsg := lastMsgs[uid]; hasMsg {
			lmPtr = &at
		}
		lmAt, lmSince := httpx.FormatLastMessageFields(lmPtr, now)
		parts[i].LastMessageAt = lmAt
		parts[i].LastMessageSinceS = lmSince
	}
}
