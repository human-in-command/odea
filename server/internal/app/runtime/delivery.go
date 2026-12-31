package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
	"odea/shared/apiv3"
)

func (s *Service) WaitConnectorDelivery(
	ctx context.Context,
	actor domain.Actor,
	in ConnectorDeliveryWaitInput,
) (ConnectorDeliveryWaitResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return ConnectorDeliveryWaitResult{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may call /api/v3/connector/wait.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	wait := in.Wait
	if wait < 0 {
		wait = 0
	}
	if wait > 55*time.Second {
		wait = 55 * time.Second
	}
	limit := in.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	// Backward compatibility: when called without a sessions list, wait for machine actions.
	if len(in.Sessions) == 0 {
		res, err := s.launches.WaitConnectorEvents(ctx, actor, wait)
		if err != nil {
			return ConnectorDeliveryWaitResult{}, err
		}
		return ConnectorDeliveryWaitResult{
			Sessions:   []ConnectorWaitSessionPage{},
			Rejected:   []ConnectorWaitRejection{},
			Actions:    res.Actions,
			Woken:      res.Woken,
			ServerTime: res.ServerTime,
		}, nil
	}

	now := s.clock.Now().UTC()
	deduped := dedupeConnectorWaitSessions(in.Sessions)
	valid, validIDs, rejected, err := s.validateConnectorWaitSessions(ctx, actor, deduped, now)
	if err != nil {
		return ConnectorDeliveryWaitResult{}, err
	}
	validSessionIDList := make([]int64, 0, len(valid))
	for _, vs := range valid {
		validSessionIDList = append(validSessionIDList, vs.state.SessionID)
	}
	pages, hasItems, err := s.collectConnectorDeliveryPages(ctx, actor, valid, validSessionIDList, limit)
	if err != nil {
		return ConnectorDeliveryWaitResult{}, err
	}
	if hasItems || len(rejected) > 0 || len(valid) == 0 || wait == 0 || s.bus == nil {
		return s.deliveryWaitResult(pages, rejected, hasItems, false), nil
	}

	sub, err := s.bus.Subscribe(
		ctx,
		shared.MachineDeliveryChannel(actor.MachineID),
		shared.ConnectorChannel(actor.MachineID),
		shared.ActionChannel(actor.MachineID),
	)
	if err != nil {
		return ConnectorDeliveryWaitResult{}, fmt.Errorf("subscribe to connector delivery channels: %w", err)
	}
	defer func() { _ = sub.Close() }()

	// Re-check after subscribing to close the race window: a session claimed
	// since this request arrived, then the messages of the listed ones.
	claimed, err := s.stores.DeliveryParity.HasOtherDeliveryClaimSince(ctx, actor.MachineID, now, validSessionIDList)
	if err != nil {
		return ConnectorDeliveryWaitResult{}, err
	}
	if claimed {
		return s.deliveryWaitResult([]ConnectorWaitSessionPage{}, rejected, true, true), nil
	}
	pages, hasItems, err = s.collectConnectorDeliveryPages(ctx, actor, valid, validSessionIDList, limit)
	if err != nil {
		return ConnectorDeliveryWaitResult{}, err
	}
	if hasItems {
		return s.deliveryWaitResult(pages, rejected, true, false), nil
	}
	return s.pollConnectorDelivery(ctx, actor, sub, valid, validIDs, validSessionIDList, rejected, limit, wait)
}

func (s *Service) deliveryWaitResult(pages []ConnectorWaitSessionPage, rejected []ConnectorWaitRejection, woken, toReread bool) ConnectorDeliveryWaitResult {
	return ConnectorDeliveryWaitResult{
		Sessions:   pages,
		Rejected:   rejected,
		Actions:    []domain.Action{},
		Woken:      woken,
		ToReread:   toReread,
		ServerTime: s.clock.Now().UTC(),
	}
}

// dedupeConnectorWaitSessions deduplicates requested sessions by session_id (last mention wins).
func dedupeConnectorWaitSessions(sessions []ConnectorWaitSessionInput) []ConnectorWaitSessionInput {
	deduped := make([]ConnectorWaitSessionInput, 0, len(sessions))
	lastIdxBySession := make(map[int64]int, len(sessions))
	for i, req := range sessions {
		lastIdxBySession[req.SessionID] = i
	}
	for i, req := range sessions {
		if lastIdxBySession[req.SessionID] == i {
			deduped = append(deduped, req)
		}
	}
	return deduped
}

type connectorDeliveryValidSession struct {
	state    domain.DeliverySessionState
	afterMsg int64
	afterBC  int64
}

func (s *Service) validateConnectorWaitSessions(ctx context.Context, actor domain.Actor, deduped []ConnectorWaitSessionInput, now time.Time) ([]connectorDeliveryValidSession, map[int64]struct{}, []ConnectorWaitRejection, error) {
	valid := make([]connectorDeliveryValidSession, 0, len(deduped))
	validIDs := make(map[int64]struct{}, len(deduped))
	rejected := make([]ConnectorWaitRejection, 0)
	for _, req := range deduped {
		st, rejection, err := s.classifyConnectorWaitSession(ctx, actor.MachineID, req)
		if err != nil {
			return nil, nil, nil, err
		}
		if rejection != nil {
			rejected = append(rejected, *rejection)
			continue
		}
		afterMsg, afterBC, rejection, err := connectorWaitSessionCursor(req, st)
		if err != nil {
			return nil, nil, nil, err
		}
		if rejection != nil {
			rejected = append(rejected, *rejection)
			continue
		}
		if err := s.updateConnectorWaitPresence(ctx, req, now); err != nil {
			return nil, nil, nil, err
		}
		valid = append(valid, connectorDeliveryValidSession{
			state:    st,
			afterMsg: afterMsg,
			afterBC:  afterBC,
		})
		validIDs[st.SessionID] = struct{}{}
	}
	return valid, validIDs, rejected, nil
}

func (s *Service) classifyConnectorWaitSession(ctx context.Context, machineID int64, req ConnectorWaitSessionInput) (domain.DeliverySessionState, *ConnectorWaitRejection, error) {
	st, err := s.stores.Delivery.GetDeliverySessionState(ctx, req.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.DeliverySessionState{}, &ConnectorWaitRejection{
				SessionID: req.SessionID,
				Code:      domain.WaitRejectedUnknown,
				Cause:     "Session was not found.",
			}, nil
		}
		return domain.DeliverySessionState{}, nil, err
	}
	if st.MachineID != machineID {
		return domain.DeliverySessionState{}, &ConnectorWaitRejection{
			SessionID: req.SessionID,
			Code:      domain.WaitRejectedUnknown,
			Cause:     "Session belongs to another machine.",
		}, nil
	}
	if st.EndedAt != nil {
		var succID *int64
		if sid, sErr := s.stores.DeliveryParity.GetSessionSuccessorID(ctx, req.SessionID); sErr == nil { // best effort: informative, the rejection stands
			succID = sid
		}
		return domain.DeliverySessionState{}, &ConnectorWaitRejection{
			SessionID: req.SessionID,
			Code:      domain.WaitRejectedSessionEnded,
			Cause:     "Session has already ended.",
			Successor: succID,
		}, nil
	}
	if st.Deliverer != "connector" {
		return domain.DeliverySessionState{}, &ConnectorWaitRejection{
			SessionID: req.SessionID,
			Code:      domain.WaitRejectedNotClaimed,
			Cause:     "Session delivery has not been claimed by the connector.",
		}, nil
	}
	return st, nil, nil
}

func connectorWaitSessionCursor(req ConnectorWaitSessionInput, st domain.DeliverySessionState) (int64, int64, *ConnectorWaitRejection, error) {
	afterMsg := st.InboxMsgCursor
	afterBC := st.InboxBCCursor
	if strings.TrimSpace(req.After) == "" {
		return afterMsg, afterBC, nil, nil
	}
	mCur, bCur, ok := ParseDeliveryCursor(req.After)
	if !ok {
		return 0, 0, &ConnectorWaitRejection{
			SessionID: req.SessionID,
			Code:      domain.WaitRejectedInvalidCursor,
			Cause:     "Cursor must match '<message_id>.<breadcrumb_id>'.",
		}, nil
	}
	return mCur, bCur, nil, nil
}

func (s *Service) updateConnectorWaitPresence(ctx context.Context, req ConnectorWaitSessionInput, now time.Time) error {
	if req.Listening {
		if err := s.stores.Delivery.UpdateDeliveryHeartbeat(ctx, req.SessionID, req.Blocked, now); err != nil {
			return err
		}
		pulseState := strings.TrimSpace(req.State)
		s.mergeSessionPresence(ctx, req.SessionID, now, func(p *ports.SessionPresence) {
			t := now
			p.LastPulseAt = &t
			if pulseState != "" {
				p.PulseState = pulseState
				switch pulseState {
				case "alive_busy":
					v := true
					p.InTurn = &v
					markSessionPresenceBusy(p, now)
				case "alive_idle":
					v := false
					p.InTurn = &v
				}
			}
		})
		return nil
	}
	if req.Blocked == nil {
		return nil
	}
	// Non-listening stream (e.g. external watch process): never refresh
	// pulse or heartbeat timestamps, only update delivery blockage if reported.
	return s.stores.DeliveryParity.UpdateDeliveryBlockageOnly(ctx, req.SessionID, *req.Blocked, now)
}

func (s *Service) collectConnectorDeliveryPages(ctx context.Context, actor domain.Actor, valid []connectorDeliveryValidSession, validSessionIDList []int64, limit int) ([]ConnectorWaitSessionPage, bool, error) {
	if len(valid) == 0 {
		return []ConnectorWaitSessionPage{}, false, nil
	}
	// Take a fresh hold/end/claim snapshot on every read pass so sessions
	// held or ended during the long-poll are skipped immediately.
	freshStates, err := s.stores.DeliveryState.GetDeliverySessionStates(ctx, validSessionIDList)
	if err != nil {
		return nil, false, err
	}
	pages := make([]ConnectorWaitSessionPage, 0, len(valid))
	hasItems := false
	for _, vs := range s.sessionsToRead(ctx, valid, freshStates) {
		fresh := freshStates[vs.state.SessionID]
		items, err := s.stores.Delivery.FetchUndeliveredItems(ctx, fresh, vs.afterMsg, vs.afterBC, limit)
		if err != nil {
			return nil, false, err
		}
		if len(items) > 0 {
			viewerOwnerID := actor.UserID
			if viewerOwnerID <= 0 {
				viewerOwnerID = fresh.OwnerUserID
			}
			items = s.prepareConnectorDeliveryItems(items, viewerOwnerID)
			hasItems = true
			pages = append(pages, ConnectorWaitSessionPage{
				SessionID: fresh.SessionID,
				Items:     items,
			})
		}
	}
	return pages, hasItems, nil
}

// sessionsToRead keeps the sessions of a pass that can be served now and may
// have something to receive, in one probe for all of them. A failed probe keeps
// every servable session, so nothing is lost, and says so in the log.
func (s *Service) sessionsToRead(ctx context.Context, valid []connectorDeliveryValidSession, freshStates map[int64]domain.DeliverySessionState) []connectorDeliveryValidSession {
	servable := make([]connectorDeliveryValidSession, 0, len(valid))
	probes := make([]runtimeports.DeliveryProbe, 0, len(valid))
	for _, vs := range valid {
		fresh, ok := freshStates[vs.state.SessionID]
		if !ok || fresh.EndedAt != nil || fresh.Deliverer != "connector" || fresh.DeliveryHeld() {
			continue
		}
		servable = append(servable, vs)
		probes = append(probes, runtimeports.DeliveryProbe{
			SessionID: fresh.SessionID, AgentID: fresh.AgentID, AfterMsgID: vs.afterMsg, AfterBCID: vs.afterBC,
		})
	}
	if len(servable) == 0 {
		return servable
	}
	pending, err := s.stores.Delivery.ListSessionsMaybePending(ctx, probes)
	if err != nil {
		if s.logger != nil && ctx.Err() == nil {
			s.logger.WarnContext(ctx, "delivery probe failed, reading every session", "error", err, "sessions", len(servable))
		}
		return servable
	}
	return slices.DeleteFunc(servable, func(vs connectorDeliveryValidSession) bool { return !pending[vs.state.SessionID] })
}

func (s *Service) prepareConnectorDeliveryItems(items []domain.DeliveryItem, viewerOwnerID int64) []domain.DeliveryItem {
	for i := range items {
		items[i] = domain.MaskCrossOwnerDeliveryItem(items[i], viewerOwnerID)
		s.applyDeliverySecret(&items[i])
		if s.secretKeys != nil {
			for j := range items[i].Files {
				f := &items[i].Files[j]
				if f.ContentKeyID != nil && f.ThreadID > 0 {
					if name, err := domain.DecryptAttachmentName(*s.secretKeys, f.ThreadID, f.ContentKeyID, f.Name); err == nil {
						f.Name = name
					}
				}
			}
			if rf := items[i].ReplyFile; rf != nil && rf.ContentKeyID != nil && rf.ThreadID > 0 {
				if name, err := domain.DecryptAttachmentName(*s.secretKeys, rf.ThreadID, rf.ContentKeyID, rf.Name); err == nil {
					rf.Name = name
				}
			}
		}
	}
	return items
}

func (s *Service) pollConnectorDelivery(ctx context.Context, actor domain.Actor, sub ports.Subscription, valid []connectorDeliveryValidSession, validIDs map[int64]struct{}, validSessionIDList []int64, rejected []ConnectorWaitRejection, limit int, wait time.Duration) (ConnectorDeliveryWaitResult, error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return s.deliveryWaitResult([]ConnectorWaitSessionPage{}, rejected, false, false), nil
		case <-timer.C:
			return s.deliveryWaitResult([]ConnectorWaitSessionPage{}, rejected, false, false), nil
		case ev, ok := <-sub.Events():
			if !ok {
				return s.deliveryWaitResult([]ConnectorWaitSessionPage{}, rejected, false, false), nil
			}
			if deliveryClaimedNeedsReread(ev, validIDs) {
				return s.deliveryWaitResult([]ConnectorWaitSessionPage{}, rejected, true, true), nil
			}
			pages, hasItems, err := s.collectConnectorDeliveryPages(ctx, actor, valid, validSessionIDList, limit)
			if err != nil {
				return ConnectorDeliveryWaitResult{}, err
			}
			if hasItems {
				return s.deliveryWaitResult(pages, rejected, true, false), nil
			}
		}
	}
}

func deliveryClaimedNeedsReread(ev ports.Event, validIDs map[int64]struct{}) bool {
	if ev.Type != string(domain.LiveTypeDeliveryClaimed) {
		return false
	}
	var claimedPayload domain.LiveDeliveryClaimed
	_ = json.Unmarshal(ev.Payload, &claimedPayload)
	if claimedPayload.SessionID == 0 {
		// Unknown payload: ask connector to re-read its list to be safe.
		return true
	}
	_, alreadyServed := validIDs[claimedPayload.SessionID]
	return !alreadyServed
}

// ClaimSessionDelivery claims persistent connector delivery ownership for an open session.
func (s *Service) ClaimSessionDelivery(ctx context.Context, actor domain.Actor, sessionID int64, deliverer string) (domain.SessionDeliverer, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.SessionDeliverer{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may claim session delivery.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	deliverer = strings.TrimSpace(deliverer)
	if deliverer == "" {
		deliverer = "connector"
	}
	if deliverer != "connector" {
		return domain.SessionDeliverer{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Deliverer must be 'connector'.",
			"Send {\"deliverer\": \"connector\"}.",
			apiv3.FieldProblem{Name: "deliverer", Problem: "must be 'connector'"},
		)
	}

	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDeliverer{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return domain.SessionDeliverer{}, err
	}
	if sess.MachineID != actor.MachineID {
		return domain.SessionDeliverer{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot claim delivery for a session belonging to another machine.",
			"Use the machine token of the owning machine.",
		)
	}
	if sess.EndedAt != nil {
		return domain.SessionDeliverer{}, domain.Conflict(
			apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", sessionID),
			"Only active sessions can be claimed for delivery.",
		)
	}

	now := s.clock.Now().UTC()
	var claimed domain.SessionDeliverer
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		claimed, txErr = s.stores.Delivery.ClaimSessionDelivery(txCtx, sessionID, actor.MachineID, deliverer, now)
		return txErr
	})
	if err != nil {
		return domain.SessionDeliverer{}, err
	}
	shared.PublishMachineWake(ctx, s.bus, s.clock, actor.MachineID, domain.LiveDeliveryClaimed{SessionID: sessionID, Deliverer: deliverer})
	s.publishUIEvent(ctx, actor.UserID, domain.LiveSessionPresence{
		SessionID: sessionID, Deliverer: &domain.LiveNullableString{Value: &deliverer},
	})
	return claimed, nil
}

// ReleaseSessionDelivery releases connector delivery ownership for a session.
func (s *Service) ReleaseSessionDelivery(ctx context.Context, actor domain.Actor, sessionID int64) error {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may release session delivery.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return err
	}
	if sess.MachineID != actor.MachineID {
		return domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot release delivery for a session belonging to another machine.",
			"Use the machine token of the owning machine.",
		)
	}
	if err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.stores.Delivery.ReleaseSessionDelivery(txCtx, sessionID, actor.MachineID)
	}); err != nil {
		return err
	}
	s.publishUIEvent(ctx, actor.UserID, domain.LiveSessionPresence{
		SessionID: sessionID, Deliverer: &domain.LiveNullableString{},
	})
	return nil
}

func ParseDeliveryCursor(raw string) (int64, int64, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 2 {
		return 0, 0, false
	}
	msgID, err1 := strconv.ParseInt(parts[0], 10, 64)
	bcID, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || msgID < 0 || bcID < 0 {
		return 0, 0, false
	}
	return msgID, bcID, true
}

type ConnectorWaitSessionInput struct {
	SessionID int64
	After     string
	Listening bool
	State     string
	Blocked   *string
}

type ConnectorDeliveryWaitInput struct {
	Wait     time.Duration
	Limit    int
	Sessions []ConnectorWaitSessionInput
}

type ConnectorWaitSessionPage struct {
	SessionID int64
	Items     []domain.DeliveryItem
}

type ConnectorWaitRejection struct {
	SessionID int64
	Code      domain.WaitRejectedCode
	Cause     string
	Successor *int64
}

type ConnectorDeliveryWaitResult struct {
	Sessions   []ConnectorWaitSessionPage
	Rejected   []ConnectorWaitRejection
	Actions    []domain.Action
	Woken      bool
	ToReread   bool
	ServerTime time.Time
}

// applyDeliverySecret replaces the masked thread text of a secret message with
// the decrypted, instruction-prefixed text for the recipient session. When the
// clear text no longer exists, the thread text says so.
func (s *Service) applyDeliverySecret(it *domain.DeliveryItem) {
	sec := it.Secret
	it.Secret = nil
	if sec == nil {
		return
	}
	sender := it.AuthorName
	if sender == "" {
		sender = it.AuthorHandle
	}
	if sec.FromSession {
		it.Content = domain.SecretWaitingBody(sender, it.ThreadID, sec)
		return
	}
	if !sec.HasPlaintext {
		it.Content += domain.SecretErasedSuffix
		return
	}
	if s.secretKeys == nil {
		return
	}
	plain, err := domain.OpenSecret(*s.secretKeys, domain.SecretAAD(it.ThreadID), sec.Envelope)
	if err != nil {
		return
	}
	it.Content = domain.SecretDeliveredBody(sender, sec.Note, string(plain))
}
