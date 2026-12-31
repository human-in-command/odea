package messaging

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// messageExtra is what a message carries beyond the page read: evidence,
// options, the soft-delete and hide marks, the addressed agent and the raw
// event data.
type messageExtra struct {
	replyToDefaulted bool
	evidence         []messageEvidenceJSON
	secretLike       []string
	options          json.RawMessage
	recommended      *int
	deletedAt        *time.Time
	deletedBy        *string
	deletedReason    *string
	hiddenAt         *time.Time
	hiddenBy         *string
	withdrawnAt      *time.Time
	forAgent         *int64
	forSession       *int64
	eventData        json.RawMessage
	eventDataRaw     []byte
	display          *string

	confidences []int
	stakes      apiv3.CardStakes
	answerMode  apiv3.QuestionAnswerMode
	urgency     apiv3.QuestionUrgency
	expiresAt   *time.Time
	expiredAt   *time.Time
	automatic   bool
}

// messagesPageData is everything loaded around a page of messages that the
// items are rendered from.
type messagesPageData struct {
	agentsMap          map[int64]httpx.AgentIdentityRow
	sessMap            map[int64]httpx.SessionRuntimeRow
	extras             map[int64]messageExtra
	answerStates       map[int64]*apiv3.QuestionAnswerState
	attachmentsByMsg   map[int64]messageAttachmentResponse
	filesByMsg         map[int64][]messageFileResponse
	replyFilesByMsg    map[int64]domain.ReplyFile
	secretsByMsg       map[int64]messageSecretResponse
	secretsMap         map[string]messageSecretResponse
	announcementsByMsg map[int64]httpx.AnnouncementResponse
	delivery           map[string]messageDeliveryResponse
	threadTeamName     string
}

// messagePageIDs are the ids a page of messages needs resolved.
type messagePageIDs struct {
	msgIDs                   []int64
	agents, sessions         map[int64]struct{}
	sysHandles, sysBareNames []string
}

// collectMessagePageIDs gathers the messages, agents and sessions a page of
// messages refers to: authors, causers, request recipients, reactors, the
// sessions of entry lines, and the agents a system line names.
func collectMessagePageIDs(items []domain.Message) messagePageIDs {
	ids := messagePageIDs{
		msgIDs:   make([]int64, 0, len(items)),
		agents:   make(map[int64]struct{}),
		sessions: make(map[int64]struct{}),
	}
	for _, m := range items {
		ids.msgIDs = append(ids.msgIDs, m.ID)
		ids.addMessage(m)
	}
	for _, m := range items {
		if m.Kind == domain.MessageKindSystem {
			refs := domain.ExtractSystemEventAgentRefs(m.EventData, m.Content)
			for _, id := range refs.AgentIDs {
				ids.agents[id] = struct{}{}
			}
			ids.sysHandles = append(ids.sysHandles, refs.Handles...)
			ids.sysBareNames = append(ids.sysBareNames, refs.BareNames...)
		}
	}
	return ids
}

// addMessage notes the agents and sessions one message refers to: its author
// and causer, its request recipients, its reactors, and the sessions an entry
// or departure line speaks of (#943).
func (ids *messagePageIDs) addMessage(m domain.Message) {
	addID := func(set map[int64]struct{}, id *int64) {
		if id != nil && *id > 0 {
			set[*id] = struct{}{}
		}
	}
	addID(ids.agents, m.AuthorAgent)
	addID(ids.sessions, m.AuthorSession)
	addID(ids.agents, m.CausedByAgent)
	addID(ids.sessions, m.CausedBySession)
	for _, rs := range m.RequestStatuses {
		addID(ids.agents, &rs.AgentID)
	}
	for _, rx := range m.Reactions {
		addID(ids.agents, &rx.AgentID)
	}
	for _, speaker := range domain.EntryLineSpeakers(m.EventData) {
		addID(ids.sessions, &speaker.SessionID)
	}
}

// nameSystemSessions adds the session names to the event data of the system lines.
func (h *Handler) nameSystemSessions(ctx context.Context, threadID int64, sessionRefs map[string]string, items []messageItemResponse) {
	names := h.sessionNames(ctx, threadID, sessionRefs)
	if len(names) == 0 {
		return
	}
	for i := range items {
		if items[i].Kind != domain.MessageKindSystem {
			continue
		}
		var data domain.LineFields
		if json.Unmarshal(items[i].EventData, &data) != nil {
			continue
		}
		b, err := json.Marshal(domain.NameSessions(data, names))
		if err != nil {
			continue
		}
		items[i].EventData = httpx.ServedEventData(httpx.CanonicalRawJSON(b))
	}
}

func (h *Handler) buildMessagesPageJSON(ctx context.Context, actor domain.Actor, threadID int64, page messagingapp.MessagePage) (messagesPageResponse, error) {
	timer := httpx.StageTimerFromContext(ctx)
	ids := collectMessagePageIDs(page.Items)
	msgIDs := ids.msgIDs
	agentIDSet := ids.agents
	if len(ids.sysHandles) > 0 || len(ids.sysBareNames) > 0 {
		for _, id := range h.reads().ResolveThreadAgentIDsByRefs(ctx, threadID, ids.sysHandles, ids.sysBareNames) {
			agentIDSet[id] = struct{}{}
		}
	}
	timer.Mark("system_refs")
	msgThreadTeamID, err := h.loadMessageThreadAgents(ctx, threadID, agentIDSet)
	if err != nil {
		return messagesPageResponse{}, err
	}
	agentIDs := httpx.Int64Keys(agentIDSet)
	sessionIDs := httpx.Int64Keys(ids.sessions)
	timer.Mark("thread_agents")
	agentsMap, sessMap := h.reads().LookupAgentIdentities(ctx, actor.UserID, agentIDs, sessionIDs)
	timer.Mark("agent_identities")
	if msgThreadTeamID > 0 {
		h.applyAvailabilityRefs(ctx, msgThreadTeamID, agentIDs, agentsMap)
	}

	timer.Mark("availability_refs")

	d := &messagesPageData{
		agentsMap:          agentsMap,
		sessMap:            sessMap,
		extras:             make(map[int64]messageExtra, len(msgIDs)),
		answerStates:       make(map[int64]*apiv3.QuestionAnswerState),
		attachmentsByMsg:   make(map[int64]messageAttachmentResponse),
		filesByMsg:         make(map[int64][]messageFileResponse),
		secretsByMsg:       make(map[int64]messageSecretResponse),
		secretsMap:         make(map[string]messageSecretResponse),
		announcementsByMsg: h.BuildAnnouncementMap(ctx, actor, msgIDs),
		delivery:           make(map[string]messageDeliveryResponse),
	}
	timer.Mark("announcements")

	if h.deps.DBReady && len(msgIDs) > 0 {
		if err := h.loadMessagePageContents(ctx, actor, threadID, msgIDs, d); err != nil {
			return messagesPageResponse{}, err
		}
	}
	if h.deps.DBReady && actor.Kind != domain.ActorSession {
		h.loadMessageDelivery(ctx, actor, threadID, page, d)
	}

	timer.Mark("delivery")
	d.threadTeamName, err = h.loadMessageThreadTeamName(ctx, threadID)
	if err != nil {
		return messagesPageResponse{}, err
	}

	timer.Mark("team_name")
	items := make([]messageItemResponse, 0, len(page.Items))
	reactionsMap := make(map[string][]httpx.ReactionGroupJSON)
	sessionRefs := map[string]string{}
	for _, m := range page.Items {
		items = append(items, d.item(actor, m, sessionRefs, reactionsMap))
	}

	h.shareHandoffLines(ctx, actor.UserID, items)
	h.nameSystemSessions(ctx, threadID, sessionRefs, items)

	timer.Mark("build_items")
	if err := h.loadThreadReactions(ctx, actor, threadID, agentsMap, reactionsMap); err != nil {
		return messagesPageResponse{}, err
	}

	timer.Mark("thread_reactions")
	resp := messagesPageResponse{
		HasMore:    page.HasMore,
		Items:      items,
		NextCursor: httpx.NullableStrPtr(page.NextCursor),
		Reactions:  reactionsMap,
		ReadsFrom:  page.ReadsFrom,
		Total:      page.Total,
	}
	if actor.Kind == domain.ActorSession && page.ReceivedUpto > 0 {
		resp.ReceivedUpto = httpx.PtrOf(page.ReceivedUpto)
	}
	if actor.Kind != domain.ActorSession {
		resp.Delivery = &d.delivery
		if len(d.secretsMap) > 0 {
			resp.Secrets = d.secretsMap
		}
		if refs := h.reads().ResolveTextRefs(ctx, actor, messageRefTexts(items)...); refs != nil {
			resp.Refs = refs
		}
		timer.Mark("refs")
	}
	return resp, nil
}

// loadMessagePageContents loads what the messages of a page carry: attachments,
// files, extras and secrets.
func (h *Handler) loadMessagePageContents(ctx context.Context, actor domain.Actor, threadID int64, msgIDs []int64, d *messagesPageData) error {
	timer := httpx.StageTimerFromContext(ctx)
	if err := h.loadMessageAttachments(ctx, msgIDs, d); err != nil {
		return err
	}
	timer.Mark("attachments")
	if err := h.loadMessageFiles(ctx, msgIDs, d); err != nil {
		return err
	}
	timer.Mark("message_files")
	h.loadReplyFiles(ctx, actor, msgIDs, d)
	timer.Mark("reply_files")
	if err := h.loadMessageExtras(ctx, actor, threadID, msgIDs, d); err != nil {
		return err
	}
	timer.Mark("message_extras")
	if err := h.loadMessageSecrets(ctx, threadID, d); err != nil {
		return err
	}
	timer.Mark("secrets")
	return nil
}

// messageRefTexts lists the texts of the items that may hold references: the
// contents, the summaries and the options.
func messageRefTexts(items []messageItemResponse) []string {
	refTexts := make([]string, 0, len(items)*2)
	for _, it := range items {
		if it.Content != "" {
			refTexts = append(refTexts, it.Content)
		}
		if it.Summary != nil && *it.Summary != "" {
			refTexts = append(refTexts, *it.Summary)
		}
		refTexts = httpx.AppendOptionRefTexts(refTexts, it.Options)
	}
	return refTexts
}

// applyAvailabilityRefs gives the agents of a team the public reference of
// their availability.
func (h *Handler) applyAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, agentsMap map[int64]httpx.AgentIdentityRow) {
	for id, ref := range h.reads().LookupAgentAvailabilityRefs(ctx, teamID, agentIDs) {
		if row, ok := agentsMap[id]; ok {
			row.PublicRef = ref
			agentsMap[id] = row
		}
	}
}
