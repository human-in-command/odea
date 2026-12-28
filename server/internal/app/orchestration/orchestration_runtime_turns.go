package orchestration

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type ConnectorAckInput struct {
	SessionID int64
	UpTo      string
}

type ConnectorAckResult struct {
	SessionID int64
	Taken     bool
	Cursor    string
	Code      domain.DeliveryAckCode
	Cause     string
}

func (s *Service) AckConnectorDelivery(
	ctx context.Context,
	actor domain.Actor,
	acks []ConnectorAckInput,
) ([]ConnectorAckResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may submit delivery acknowledgements.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	results, parsed, sessionIDs := parseConnectorAcks(acks)
	if len(sessionIDs) > 0 {
		valid, err := s.validateParsedAcks(ctx, actor, parsed, sessionIDs, results)
		if err != nil {
			return nil, err
		}
		if len(valid) > 0 {
			if err := s.advanceValidAcksTx(ctx, valid, results, now); err != nil {
				return nil, err
			}
		}
	}
	s.publishReceiptUpdated(ctx, actor, results, now)
	return results, nil
}

type parsedConnectorAck struct {
	idx       int
	sessionID int64
	msgCur    int64
	bcCur     int64
	wakeMode  domain.WakeMode
}

// parseConnectorAcks deduplicates valid acks by session_id (largest
// (msgCur, bcCur) wins), while still reporting malformed cursor entries individually.
func parseConnectorAcks(acks []ConnectorAckInput) ([]ConnectorAckResult, []parsedConnectorAck, []int64) {
	results := make([]ConnectorAckResult, 0, len(acks))
	parsed := make([]parsedConnectorAck, 0, len(acks))
	validIdxBySession := make(map[int64]int, len(acks))
	sessionIDs := make([]int64, 0, len(acks))
	for _, a := range acks {
		msgCur, bcCur, ok := ParseDeliveryCursor(a.UpTo)
		if !ok {
			results = append(results, ConnectorAckResult{
				SessionID: a.SessionID,
				Taken:     false,
				Code:      domain.DeliveryAckInvalidCursor,
				Cause:     "Cursor must match '<message_id>.<breadcrumb_id>'.",
			})
			continue
		}
		if pIdx, exists := validIdxBySession[a.SessionID]; exists {
			prev := parsed[pIdx]
			if msgCur > prev.msgCur || (msgCur == prev.msgCur && bcCur > prev.bcCur) {
				parsed[pIdx].msgCur = msgCur
				parsed[pIdx].bcCur = bcCur
			}
			continue
		}
		resIdx := len(results)
		results = append(results, ConnectorAckResult{SessionID: a.SessionID})
		validIdxBySession[a.SessionID] = len(parsed)
		parsed = append(parsed, parsedConnectorAck{
			idx:       resIdx,
			sessionID: a.SessionID,
			msgCur:    msgCur,
			bcCur:     bcCur,
		})
		sessionIDs = append(sessionIDs, a.SessionID)
	}
	return results, parsed, sessionIDs
}

func (s *Service) validateParsedAcks(ctx context.Context, actor domain.Actor, parsed []parsedConnectorAck, sessionIDs []int64, results []ConnectorAckResult) ([]parsedConnectorAck, error) {
	states, err := s.stores.DeliveryState.GetDeliverySessionStates(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	maxMsgID, maxBCID, bErr := s.stores.DeliveryParity.GetMaxDeliveryIDs(ctx)
	if bErr != nil {
		return nil, bErr
	}
	valid := make([]parsedConnectorAck, 0, len(parsed))
	for _, p := range parsed {
		st, ok := states[p.sessionID]
		if !ok {
			results[p.idx] = ConnectorAckResult{
				SessionID: p.sessionID,
				Taken:     false,
				Code:      domain.DeliveryAckUnknown,
				Cause:     "Session was not found.",
			}
			continue
		}
		if st.MachineID != actor.MachineID {
			results[p.idx] = ConnectorAckResult{
				SessionID: p.sessionID,
				Taken:     false,
				Code:      domain.DeliveryAckUnknown,
				Cause:     "Session belongs to another machine.",
			}
			continue
		}
		if st.EndedAt != nil {
			results[p.idx] = ConnectorAckResult{
				SessionID: p.sessionID,
				Taken:     false,
				Code:      domain.DeliveryAckSessionEnded,
				Cause:     "Session has already ended.",
			}
			continue
		}
		if p.msgCur > maxMsgID || p.bcCur > maxBCID {
			results[p.idx] = ConnectorAckResult{
				SessionID: p.sessionID,
				Taken:     false,
				Code:      domain.DeliveryAckFutureCursor,
				Cause:     "Cursor exceeds existing message or breadcrumb IDs.",
			}
			continue
		}
		p.wakeMode = st.WakeMode
		valid = append(valid, p)
	}
	return valid, nil
}

func (s *Service) advanceValidAcksTx(ctx context.Context, valid []parsedConnectorAck, results []ConnectorAckResult, now time.Time) error {
	// Acquire session row locks in deterministic ascending session_id
	// order within a single transaction to avoid deadlocks and cut
	// transaction overhead for batched acknowledgements.
	// The order protects one batch from another; the lock is FOR NO KEY UPDATE, so
	// a row naming a session does not wait for it (see AdvanceDeliveryCursor).
	sort.SliceStable(valid, func(i, j int) bool {
		return valid[i].sessionID < valid[j].sessionID
	})
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		for _, p := range valid {
			if err := s.advanceParsedAckInTx(txCtx, p, results, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) advanceParsedAckInTx(txCtx context.Context, p parsedConnectorAck, results []ConnectorAckResult, now time.Time) error {
	newMsg, newBC, txErr := s.stores.TurnWaits.AdvanceDeliveryCursor(txCtx, p.sessionID, p.msgCur, p.bcCur, p.wakeMode, now)
	if txErr != nil {
		return txErr
	}
	if p.msgCur > 0 {
		if _, txErr := s.stores.Secrets.MarkSecretsReceivedUpTo(txCtx, p.sessionID, p.msgCur, now); txErr != nil {
			return txErr
		}
	}
	results[p.idx] = ConnectorAckResult{
		SessionID: p.sessionID,
		Taken:     true,
		Cursor:    fmt.Sprintf("%d.%d", newMsg, newBC),
	}
	return nil
}

func (s *Service) publishReceiptUpdated(ctx context.Context, actor domain.Actor, results []ConnectorAckResult, now time.Time) {
	if s.bus == nil {
		return
	}
	takenSIDs := make([]int64, 0, len(results))
	for _, res := range results {
		if res.Taken && res.SessionID > 0 {
			takenSIDs = append(takenSIDs, res.SessionID)
		}
	}
	if len(takenSIDs) == 0 {
		return
	}
	var targets []orchestrationports.ReceiptTarget
	if s.stores.TurnWaits != nil {
		targets, _ = s.stores.TurnWaits.ListAckedReceiptTargets(ctx, takenSIDs, now) // best effort: the fallback event below refreshes the screens
	}
	if len(targets) == 0 {
		// Fallback when no thread receipt moved (e.g. breadcrumb-only ACK).
		ev, _ := ports.NewEvent(domain.LiveReceiptUpdated{MachineID: actor.MachineID}, "", now)
		if actor.UserID > 0 {
			ch := fmt.Sprintf("user_%d", actor.UserID)
			ev.Channel = ch
			_ = s.bus.Publish(ctx, ch, ev)
		}
		return
	}
	for _, tgt := range targets {
		sid := tgt.SessionID
		upto := tgt.ReceivedUpto
		ev, _ := ports.NewEvent(domain.LiveReceiptUpdated{
			MachineID:    actor.MachineID,
			ThreadID:     tgt.ThreadID,
			SessionID:    &sid,
			ReceivedUpto: &upto,
		}, "", now)
		for _, ch := range receiptUpdatedChannels(actor, tgt) {
			ev.Channel = ch
			_ = s.bus.Publish(ctx, ch, ev)
		}
	}
}

func receiptUpdatedChannels(actor domain.Actor, tgt orchestrationports.ReceiptTarget) []string {
	seen := make(map[string]struct{}, 4+len(tgt.ParticipantUserIDs))
	channels := make([]string, 0, 4+len(tgt.ParticipantUserIDs))
	add := func(ch string) {
		if _, ok := seen[ch]; ok {
			return
		}
		seen[ch] = struct{}{}
		channels = append(channels, ch)
	}
	if actor.UserID > 0 {
		add(fmt.Sprintf("user_%d", actor.UserID))
	}
	if tgt.OwnerUserID != nil && *tgt.OwnerUserID > 0 {
		add(fmt.Sprintf("user_%d", *tgt.OwnerUserID))
	}
	for _, uid := range tgt.ParticipantUserIDs {
		if uid > 0 {
			add(fmt.Sprintf("user_%d", uid))
		}
	}
	th := domain.Thread{TeamID: tgt.TeamID, TeamVisibility: tgt.TeamVisibility}
	if th.PublishesToTeamChannel() {
		add(fmt.Sprintf("team_%d", *tgt.TeamID))
	}
	return channels
}

func (s *Service) AnnounceTurnWait(
	ctx context.Context,
	actor domain.Actor,
	sessionID int64,
	messageIDs []int64,
	since time.Time,
) (int64, error) {
	sess, err := s.loadAnnounceTurnSession(ctx, actor, sessionID, messageIDs)
	if err != nil {
		return 0, err
	}
	th, open, err := s.resolveAnnounceThread(ctx, actor, sess, messageIDs)
	if err != nil {
		return 0, err
	}
	if !open {
		// Closed or archived thread: return 0 without writing a notice.
		return 0, nil
	}
	now := s.clock.Now().UTC()
	if since.IsZero() {
		since = now
	}
	return s.recordAnnounceTurnWait(ctx, sess, th, messageIDs, since, now)
}

func (s *Service) loadAnnounceTurnSession(ctx context.Context, actor domain.Actor, sessionID int64, messageIDs []int64) (domain.SessionDetail, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may announce pending turn waits.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	if len(messageIDs) == 0 {
		return domain.SessionDetail{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"At least one message_id is required.",
			"Provide one or more message IDs.",
			apiv3.FieldProblem{Name: "message_ids", Problem: "must not be empty"},
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return domain.SessionDetail{}, err
	}
	if sess.MachineID != actor.MachineID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"Session belongs to another machine.",
			"Use the token of the owning machine.",
		)
	}
	if sess.EndedAt != nil {
		return domain.SessionDetail{}, domain.Conflict(
			apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", sessionID),
			"Ended sessions cannot record turn waits.",
		)
	}
	if s.messaging == nil {
		return domain.SessionDetail{}, fmt.Errorf("messaging service not configured")
	}
	return sess, nil
}

func (s *Service) resolveAnnounceThread(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, messageIDs []int64) (domain.Thread, bool, error) {
	var threadID int64
	for _, mid := range messageIDs {
		msg, err := s.messaging.LoadMessage(ctx, mid)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.Thread{}, false, domain.NotFound(
					apiv3.CodeNotFound,
					fmt.Sprintf("Message %d was not found.", mid),
					"Verify the message identifier.",
				)
			}
			return domain.Thread{}, false, err
		}
		if threadID == 0 {
			threadID = msg.ThreadID
		} else if msg.ThreadID != threadID {
			return domain.Thread{}, false, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"All pending messages must belong to the same thread.",
				"Group message_ids by thread.",
				apiv3.FieldProblem{Name: "message_ids", Problem: "must belong to a single thread"},
			)
		}
	}
	th, err := s.messaging.LoadThread(ctx, threadID)
	if err != nil {
		return domain.Thread{}, false, err
	}
	if err := s.announceSessionParticipates(ctx, actor, sess, th, messageIDs[0]); err != nil {
		return domain.Thread{}, false, err
	}
	return th, th.State == domain.ThreadStateOpen, nil
}

func (s *Service) announceSessionParticipates(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, th domain.Thread, messageID int64) error {
	// Verify that the session (or its agent) participates in the target thread.
	hasPart, err := s.messaging.HasParticipant(ctx, th.ID, sess.AgentID, sess.ID)
	if err != nil {
		return err
	}
	if !hasPart {
		// The thread comes from the message: answer about the message.
		// The caller is the machine: admission is the announced session's.
		actor.AgentID, actor.SessionID = sess.AgentID, sess.ID
		ref, err := s.messaging.RefuseOutsideThread(ctx, actor, th, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Message %d was not found.", messageID),
			"Verify the message identifier.",
		))
		if err != nil {
			return err
		}
		return ref
	}
	return nil
}

func (s *Service) recordAnnounceTurnWait(ctx context.Context, sess domain.SessionDetail, th domain.Thread, messageIDs []int64, since, now time.Time) (int64, error) {
	var lineID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		id, txErr := s.createAnnounceTurnWaitInTx(txCtx, sess, th, messageIDs, since, now)
		lineID = id
		return txErr
	})
	if err != nil {
		return 0, err
	}
	return lineID, nil
}

func (s *Service) createAnnounceTurnWaitInTx(txCtx context.Context, sess domain.SessionDetail, th domain.Thread, messageIDs []int64, since, now time.Time) (int64, error) {
	sid := sess.ID
	aid := sess.AgentID
	waitEvent, eventData, err := domain.EncodeEventFields(domain.WaitingTurnEvent{
		MessageIDs: messageIDs,
		SessionID:  sess.ID,
		Since:      since.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return 0, err
	}
	lineText := fmt.Sprintf("⏳ %s (%s) is busy with a turn — %d message(s) waiting for delivery.", sess.Handle(), sess.Code, len(messageIDs))
	createdMsg, err := s.messaging.CreateMessageInTx(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &aid,
		CausedBySession: &sid,
		Content:         lineText,
		Event:           waitEvent,
		EventData:       eventData,
		CreatedAt:       now,
	})
	if err != nil {
		return 0, err
	}
	if _, err = s.stores.TurnWaits.CreateTurnWait(txCtx, sess.ID, th.ID, createdMsg.ID, messageIDs, since.UTC(), now); err != nil {
		return 0, err
	}
	return createdMsg.ID, nil
}

func (s *Service) MarkTurnWaitDelivered(ctx context.Context, actor domain.Actor, sessionID, lineID int64) (bool, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return false, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may mark turn waits delivered.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return false, err
	}
	if sess.MachineID != actor.MachineID {
		return false, domain.Forbidden(
			apiv3.CodeForeignSession,
			"Session belongs to another machine.",
			"Use the token of the owning machine.",
		)
	}
	tw, err := s.stores.TurnWaits.GetTurnWait(ctx, sessionID, lineID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Turn wait line %d was not found for session %d.", lineID, sessionID),
				"Verify the line identifier.",
			)
		}
		return false, err
	}

	now := s.clock.Now().UTC()
	var placed bool
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		marked, err := s.stores.TurnWaits.MarkTurnWaitDelivered(txCtx, sessionID, lineID, now)
		if err != nil {
			return err
		}
		if s.messaging != nil {
			sid := sess.ID
			_, added, err := s.messaging.AddReactionInTx(txCtx, domain.Reaction{
				MessageID: lineID,
				ThreadID:  tw.ThreadID,
				AgentID:   sess.AgentID,
				SessionID: &sid,
				Emoji:     "✅",
				CreatedAt: now,
			})
			if err != nil {
				return err
			}
			placed = marked || added
		} else {
			placed = marked
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return placed, nil
}

type ServedWelcomeInput struct {
	Tool          string
	Source        string
	Body          string
	Characters    int
	Bytes         int
	MaxCharacters int
	MaxBytes      int
	Short         bool
}

func (s *Service) SaveServedWelcome(ctx context.Context, actor domain.Actor, sessionID int64, in ServedWelcomeInput) (domain.ServedWelcome, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.ServedWelcome{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may save served welcomes.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ServedWelcome{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return domain.ServedWelcome{}, err
	}
	if sess.MachineID != actor.MachineID {
		return domain.ServedWelcome{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"Session belongs to another machine.",
			"Use the token of the owning machine.",
		)
	}
	tool := strings.TrimSpace(in.Tool)
	if tool == "" {
		tool = sess.AgentType
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "startup"
	}
	in.Body = domain.NormalizeServedWelcomeBody(in.Body)
	now := s.clock.Now().UTC()
	var saved domain.ServedWelcome
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		saved, txErr = s.stores.ConnectorTelemetry.UpsertServedWelcome(txCtx, domain.ServedWelcome{
			SessionID:     sessionID,
			Tool:          tool,
			Source:        source,
			Body:          in.Body,
			Characters:    max(0, in.Characters),
			Bytes:         max(0, in.Bytes),
			MaxCharacters: max(0, in.MaxCharacters),
			MaxBytes:      max(0, in.MaxBytes),
			IsShort:       in.Short,
			ServedAt:      now,
		})
		return txErr
	})
	return saved, err
}
