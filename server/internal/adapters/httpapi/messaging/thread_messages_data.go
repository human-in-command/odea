package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// loadMessageThreadAgents adds the thread's participants, pending invite
// targets and reactors to agentIDSet, so participants and reactions always
// have public names resolved for foreign agents, and returns the thread's team.
func (h *Handler) loadMessageThreadAgents(ctx context.Context, threadID int64, agentIDSet map[int64]struct{}) (int64, error) {
	var msgThreadTeamID int64
	if h.deps.Messaging == nil || threadID <= 0 {
		return msgThreadTeamID, nil
	}
	tidPtr, err := h.deps.Messaging.GetThreadTeamID(ctx, threadID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return 0, err
	}
	if err == nil && tidPtr != nil && *tidPtr > 0 {
		msgThreadTeamID = *tidPtr
	}
	aids, err := h.deps.Messaging.ListThreadInvolvedAgentIDs(ctx, threadID)
	if err != nil {
		return 0, err
	}
	for _, aid := range aids {
		if aid > 0 {
			agentIDSet[aid] = struct{}{}
		}
	}
	return msgThreadTeamID, nil
}

// loadMessageThreadTeamName loads the name of the team of a team-scoped thread.
func (h *Handler) loadMessageThreadTeamName(ctx context.Context, threadID int64) (string, error) {
	if h.deps.Messaging == nil || threadID <= 0 {
		return "", nil
	}
	name, err := h.deps.Messaging.GetTeamThreadTeamName(ctx, threadID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return name, nil
}

// loadMessageAttachments loads the attachment of each message.
func (h *Handler) loadMessageAttachments(ctx context.Context, msgIDs []int64, d *messagesPageData) error {
	if h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListMessageAttachmentsRaw(ctx, msgIDs)
	if err != nil {
		return err
	}
	for _, r := range rows {
		d.attachmentsByMsg[r.MsgID] = messageAttachmentResponse{
			Archived: r.ArchivedAt != nil,
			DeckID:   r.DeckID,
			ID:       r.AttID,
			InDeck:   r.DeckID != nil,
			Name:     r.AttName,
			Size:     r.SizeBytes,
			Type:     r.AttType,
		}
	}
	return nil
}

// loadMessageFiles loads the files of each message, in order.
func (h *Handler) loadMessageFiles(ctx context.Context, msgIDs []int64, d *messagesPageData) error {
	if h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListMessageFilesRaw(ctx, msgIDs)
	if err != nil {
		return err
	}
	for _, r := range rows {
		d.filesByMsg[r.MsgID] = append(d.filesByMsg[r.MsgID], messageFileResponse{
			Archived:    r.Archived,
			ContentType: r.AttType,
			ID:          r.AttID,
			Name:        r.AttName,
			SizeBytes:   r.SizeBytes,
		})
	}
	return nil
}

// messageExtraNeeds are the identities that the extras of a page name and the
// page's own identities lack.
type messageExtraNeeds struct {
	agents, sessions   []int64
	handles, bareNames []string
}

func decodeEvidenceSlice(raw []byte) []messageEvidenceJSON {
	if len(raw) == 0 {
		return []messageEvidenceJSON{}
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return []messageEvidenceJSON{}
	}
	out := make([]messageEvidenceJSON, 0, len(items))
	for _, it := range items {
		var obj map[string]json.RawMessage
		var ev messageEvidenceJSON
		if json.Unmarshal(it, &obj) == nil && obj != nil && json.Unmarshal(it, &ev) == nil {
			out = append(out, ev)
			continue
		}
		var s string
		if json.Unmarshal(it, &s) == nil && s != "" {
			out = append(out, messageEvidenceJSON{Command: s})
		}
	}
	return out
}

// decodeConfidences reads a card's stored confidences; unreadable ones are
// absent.
func decodeConfidences(raw []byte) []int {
	var out []int
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// decodeMessageExtraJSON decodes the JSON columns of a message's extras, with
// the empty defaults the wire shape needs.
func decodeMessageExtraJSON(ex *messageExtra, evRaw, secRaw, optRaw, evtRaw []byte) {
	ex.evidence = decodeEvidenceSlice(evRaw)
	ex.secretLike = httpx.DecodeStringSlice(secRaw)
	ex.options = httpx.CanonicalRawJSON(optRaw)
	if len(evtRaw) > 0 {
		ex.eventDataRaw = append([]byte(nil), evtRaw...)
		ex.eventData = httpx.CanonicalRawJSON(evtRaw)
	}
}

// addExtra notes the agents and sessions that a message's extras name (its
// event data, the agent and session it is addressed to) and the page lacks.
func (n *messageExtraNeeds) addExtra(ex messageExtra, d *messagesPageData) {
	if len(ex.eventDataRaw) > 0 {
		eRefs := domain.ExtractSystemEventAgentRefs(ex.eventDataRaw, "")
		for _, aid := range eRefs.AgentIDs {
			if _, ok := d.agentsMap[aid]; !ok {
				n.agents = append(n.agents, aid)
			}
		}
		n.handles = append(n.handles, eRefs.Handles...)
		n.bareNames = append(n.bareNames, eRefs.BareNames...)
	}
	if ex.forAgent != nil && *ex.forAgent > 0 {
		if _, ok := d.agentsMap[*ex.forAgent]; !ok {
			n.agents = append(n.agents, *ex.forAgent)
		}
	}
	if ex.forSession != nil && *ex.forSession > 0 {
		if _, ok := d.sessMap[*ex.forSession]; !ok {
			n.sessions = append(n.sessions, *ex.forSession)
		}
	}
}

// loadMessageExtras loads what the messages carry beyond the page read, and
// the identities of the agents and sessions it names that the page did not.
func (h *Handler) loadMessageExtras(ctx context.Context, actor domain.Actor, threadID int64, msgIDs []int64, d *messagesPageData) error {
	if h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListMessageExtrasRaw(ctx, msgIDs)
	if err != nil {
		return nil
	}
	var needs messageExtraNeeds
	for _, r := range rows {
		ex := messageExtra{
			replyToDefaulted: r.ReplyToDefaulted,
			recommended:      r.Recommended,
			deletedAt:        r.DeletedAt,
			deletedBy:        r.DeletedBy,
			deletedReason:    r.DeletedReason,
			hiddenAt:         r.HiddenAt,
			hiddenBy:         r.HiddenBy,
			withdrawnAt:      r.WithdrawnAt,
			forAgent:         r.ForAgent,
			forSession:       r.ForSession,
			display:          r.Display,
			confidences:      decodeConfidences(r.ConfidencesRaw),
			stakes:           apiv3.CardStakes(r.Stakes),
			answerMode:       r.AnswerMode,
			urgency:          r.Urgency,
			expiresAt:        r.ExpiresAt,
			expiredAt:        r.ExpiredAt,
			automatic:        r.IsAutomaticAnswer,
		}
		decodeMessageExtraJSON(&ex, r.EvRaw, r.SecRaw, r.OptRaw, r.EvtRaw)
		needs.addExtra(ex, d)
		d.extras[r.ID] = ex
	}
	states, err := h.deps.Messaging.ListQuestionAnswerStates(ctx, msgIDs, actor.Kind == domain.ActorOperator)
	if err != nil {
		return err
	}
	d.answerStates = states
	h.loadExtraIdentities(ctx, actor, threadID, needs, d)
	return nil
}

// loadExtraIdentities looks up the identities the extras named and the page
// lacked, and adds them to the page's.
func (h *Handler) loadExtraIdentities(ctx context.Context, actor domain.Actor, threadID int64, needs messageExtraNeeds, d *messagesPageData) {
	if len(needs.handles) > 0 || len(needs.bareNames) > 0 {
		for _, aid := range h.reads().ResolveThreadAgentIDsByRefs(ctx, threadID, needs.handles, needs.bareNames) {
			if _, ok := d.agentsMap[aid]; !ok {
				needs.agents = append(needs.agents, aid)
			}
		}
	}
	if len(needs.agents) == 0 && len(needs.sessions) == 0 {
		return
	}
	moreAgents, moreSess := h.reads().LookupAgentIdentities(ctx, actor.UserID, needs.agents, needs.sessions)
	for k, v := range moreAgents {
		d.agentsMap[k] = v
	}
	for k, v := range moreSess {
		d.sessMap[k] = v
	}
}

// loadMessageSecrets loads the metadata of the secrets entrusted in the
// thread; never the plaintext.
func (h *Handler) loadMessageSecrets(ctx context.Context, threadID int64, d *messagesPageData) error {
	if h.deps.Messaging == nil {
		return nil
	}
	secretsByMsg, secretsMap := d.secretsByMsg, d.secretsMap
	rows, err := h.deps.Messaging.ListThreadSecretMeta(ctx, threadID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		st := domain.MessageSecretState(domain.MessageSecretStatePending)
		if r.ErasedAt != nil {
			st = domain.MessageSecretStateErased
		}
		sObj := messageSecretResponse{
			ErasedAt:   httpx.NullableTimeStr(r.ErasedAt),
			ExpiresAt:  r.ExpiresAt.UTC().Format(time.RFC3339Nano),
			Reason:     r.ErasedReason,
			Received:   r.GotCnt,
			Recipients: r.RecCnt,
			State:      st,
		}
		secretsByMsg[r.MsgID] = sObj
		secretsMap[strconv.FormatInt(r.MsgID, 10)] = sObj
	}
	return nil
}

// loadThreadReactions fills, for operator views, the full-thread reactions
// map, so incremental polls (?after=) do not wipe existing reactions when the
// page is empty.
func (h *Handler) loadThreadReactions(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]httpx.AgentIdentityRow, reactionsMap map[string][]httpx.ReactionGroupJSON) error {
	if actor.Kind == domain.ActorSession || h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListThreadReactionsRaw(ctx, threadID)
	if err != nil {
		return err
	}
	byMsg := make(map[int64][]domain.Reaction)
	for _, rx := range rows {
		byMsg[rx.MessageID] = append(byMsg[rx.MessageID], rx)
	}
	for mid, list := range byMsg {
		maskedRx := httpx.MaskReactionsForViewer(list, actor.UserID, agentsMap)
		reactionsMap[strconv.FormatInt(mid, 10)] = httpx.ReactionGroupsToJSON(domain.GroupReactions(maskedRx, actor))
	}
	return nil
}

// loadReplyFiles reads the files the replies of the page answer, as actor sees them.
func (h *Handler) loadReplyFiles(ctx context.Context, actor domain.Actor, msgIDs []int64, d *messagesPageData) {
	files, err := h.deps.Messaging.ListSeenReplyFiles(ctx, actor, msgIDs)
	if err != nil {
		h.deps.Logger.Warn("load reply files", "error", err)
		return
	}
	d.replyFilesByMsg = files
}
