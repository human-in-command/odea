package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type ConnectorActivityPermission struct {
	Tool        string
	Description string
}

// Zero disables card creation (open cards still close). The default is ten minutes.
func (s *Service) SetPermissionWaitThreshold(d time.Duration) {
	s.permissionWaitThreshold = &d
}

func (s *Service) permissionWaitThresholdValue() time.Duration {
	if s.permissionWaitThreshold != nil {
		return *s.permissionWaitThreshold
	}
	return domain.PermissionWaitDefaultThreshold
}

// Collected so that the caller wakes long-polling connectors after the transaction.
type closedPermissionRequest struct {
	RequestID string
	State     string
}

// The sessions that may create a card are locked first, in ascending id order, so two batches never
// lock rows in opposite orders; the answers keep the order in which the sessions were reported.
func (s *Service) followConnectorActivityPermissionsInTx(txCtx context.Context, work []*connectorActivityWork, now time.Time) ([]closedPermissionRequest, []int64, error) {
	lockIDs, waitIDs, reqIDs, hasDup := collectPermissionWorkIDs(work)
	if len(waitIDs) == 0 {
		return nil, nil, nil
	}
	if len(lockIDs) > 0 {
		if err := s.stores.PermissionWaits.LockSessionRows(txCtx, lockIDs); err != nil {
			return nil, nil, err
		}
	}
	var (
		openWaitsBySession map[int64][]domain.OpenPermissionWait
		openReqsBySession  map[int64][]domain.PermissionRequest
		err                error
	)
	if !hasDup {
		openWaitsBySession, err = s.stores.PermissionWaits.ListOpenPermissionWaitsBatch(txCtx, waitIDs)
		if err != nil {
			return nil, nil, err
		}
		if len(reqIDs) > 0 {
			openReqsBySession, err = s.stores.PermissionLifecycle.ListOpenPermissionRequestsBatch(txCtx, reqIDs)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	var closedReqs []closedPermissionRequest
	var changedIDs []int64
	for _, w := range work {
		if w == nil || w.normState == "" {
			continue
		}
		openWaits, openReqs, loadErr := s.permissionSnapshotForWork(txCtx, w, hasDup, openWaitsBySession, openReqsBySession)
		if loadErr != nil {
			return nil, nil, loadErr
		}
		perm := connectorActivityPermissionBlock(w)
		closed, changed, txErr := s.followPermissionWaitLoaded(txCtx, w.it.SessionID, w.normState, strings.TrimSpace(w.it.Detail), w.it.Since, perm, openWaits, openReqs, now)
		if txErr != nil {
			return nil, nil, txErr
		}
		closedReqs = append(closedReqs, closed...)
		if changed || len(closed) > 0 {
			changedIDs = append(changedIDs, w.it.SessionID)
		}
	}
	return closedReqs, changedIDs, nil
}

func collectPermissionWorkIDs(work []*connectorActivityWork) (lockIDs, waitIDs, reqIDs []int64, hasDup bool) {
	locked := make(map[int64]bool, len(work))
	seenWait := make(map[int64]bool, len(work))
	seenReq := make(map[int64]bool, len(work))
	for _, w := range work {
		if w == nil || w.normState == "" {
			continue
		}
		id := w.it.SessionID
		if seenWait[id] {
			hasDup = true
		} else {
			seenWait[id] = true
			waitIDs = append(waitIDs, id)
		}
		if !locked[id] && connectorActivityPermissionKey(w) != "" {
			locked[id] = true
			lockIDs = append(lockIDs, id)
		}
		if (w.normState == "working" || w.normState == "idle") && w.it.Since != nil && !seenReq[id] {
			seenReq[id] = true
			reqIDs = append(reqIDs, id)
		}
	}
	sort.Slice(lockIDs, func(i, j int) bool { return lockIDs[i] < lockIDs[j] })
	return lockIDs, waitIDs, reqIDs, hasDup
}

func (s *Service) permissionSnapshotForWork(
	txCtx context.Context,
	item *connectorActivityWork,
	sequential bool,
	openWaitsBySession map[int64][]domain.OpenPermissionWait,
	openReqsBySession map[int64][]domain.PermissionRequest,
) ([]domain.OpenPermissionWait, []domain.PermissionRequest, error) {
	if !sequential {
		return openWaitsBySession[item.it.SessionID], openReqsBySession[item.it.SessionID], nil
	}
	waitsMap, err := s.stores.PermissionWaits.ListOpenPermissionWaitsBatch(txCtx, []int64{item.it.SessionID})
	if err != nil {
		return nil, nil, err
	}
	var reqs []domain.PermissionRequest
	if (item.normState == "working" || item.normState == "idle") && item.it.Since != nil {
		reqsMap, reqErr := s.stores.PermissionLifecycle.ListOpenPermissionRequestsBatch(txCtx, []int64{item.it.SessionID})
		if reqErr != nil {
			return nil, nil, reqErr
		}
		reqs = reqsMap[item.it.SessionID]
	}
	return waitsMap[item.it.SessionID], reqs, nil
}

func connectorActivityPermissionBlock(w *connectorActivityWork) *domain.PermissionBlock {
	if w.it.Permission == nil {
		return nil
	}
	return domain.NewPermissionBlock(w.it.Permission.Tool, w.it.Permission.Description)
}

// Same key as syncPermissionWaitCards: only a report with a key may create a card and needs its
// session row locked.
func connectorActivityPermissionKey(w *connectorActivityWork) string {
	return domain.PermissionBlockKey(w.normState, strings.TrimSpace(w.it.Detail), w.it.Since, connectorActivityPermissionBlock(w))
}

// It runs inside the caller's transaction using the preloaded open waits and
// permission requests. changed reports a card created, completed or closed.
func (s *Service) followPermissionWaitLoaded(
	ctx context.Context,
	sessionID int64,
	state, detail string,
	since *time.Time,
	perm *domain.PermissionBlock,
	openWaits []domain.OpenPermissionWait,
	openReqs []domain.PermissionRequest,
	now time.Time,
) (closed []closedPermissionRequest, changed bool, err error) {
	changed, err = s.syncPermissionWaitCards(ctx, sessionID, state, detail, since, perm, openWaits, now)
	if err != nil {
		return nil, false, err
	}
	if (state != "working" && state != "idle") || since == nil {
		return nil, changed, nil
	}
	closed, err = s.closeAnsweredPermissionRequests(ctx, openReqs, since, now)
	return closed, changed, err
}

func (s *Service) syncPermissionWaitCards(
	ctx context.Context,
	sessionID int64,
	state, detail string,
	since *time.Time,
	perm *domain.PermissionBlock,
	open []domain.OpenPermissionWait,
	now time.Time,
) (changed bool, err error) {
	// Only a report that may create a card needs to be serialized: the
	// caller locks those session rows, in ascending id order, before
	// following the batch (see followConnectorActivityPermissionsInTx).
	key := domain.PermissionBlockKey(state, detail, since, perm)
	existing := false
	if key != "" {
		existing, err = s.stores.PermissionWaits.PermissionWaitExistsForKey(ctx, sessionID, key)
		if err != nil {
			return false, err
		}
	}
	closeIDs, create := domain.DecidePermissionWait(state, key, open, existing, now, s.permissionWaitThresholdValue())
	for _, id := range closeIDs {
		if _, err := s.stores.PermissionWaits.ClosePermissionWait(ctx, id, domain.ActionStateDone,
			domain.PermissionWaitResult{By: domain.HumanAddressSuffix, Observed: "resumed"}, now); err != nil {
			return false, err
		}
		changed = true
	}
	if create {
		_, err := s.stores.PermissionWaits.CreatePermissionWait(ctx, sessionID, key, perm, now)
		return true, err
	}
	if perm.IsEmpty() || perm.Description == "" {
		return changed, nil
	}
	// The connector read the command after the card was created.
	skip := make(map[int64]struct{}, len(closeIDs))
	for _, id := range closeIDs {
		skip[id] = struct{}{}
	}
	for _, o := range open {
		if _, closed := skip[o.ID]; closed || o.Key != key || o.HasDescription {
			continue
		}
		if err := s.stores.PermissionWaits.SetPermissionWaitDescription(ctx, o.ID, perm); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

func (s *Service) closeAnsweredPermissionRequests(
	ctx context.Context,
	reqs []domain.PermissionRequest,
	since *time.Time,
	now time.Time,
) ([]closedPermissionRequest, error) {
	var closedRequests []closedPermissionRequest
	for _, pr := range reqs {
		// Only a known non-waiting state that started after the request
		// says the dialog was answered elsewhere.
		if !since.After(pr.Since) {
			continue
		}
		closed, err := s.stores.Permissions.ClosePermissionRequest(ctx, pr.RequestID, pr.MachineID, "answered_elsewhere", "answered_elsewhere", now)
		if err != nil {
			return nil, err
		}
		if !closed {
			continue
		}
		sid, oid := pr.SessionID, pr.ID
		details, _ := json.Marshal(permissionClosedDetails{By: "activity", RequestID: pr.RequestID, State: "answered_elsewhere"})
		if err := s.stores.Permissions.RecordAuditLog(ctx, domain.AuditLogEntry{
			At:             now,
			ActorKind:      "service",
			ActorSessionID: &sid,
			Action:         "permission.closed",
			ObjectType:     "permission_request",
			ObjectID:       &oid,
			Details:        details,
		}); err != nil {
			return nil, err
		}
		closedRequests = append(closedRequests, closedPermissionRequest{RequestID: pr.RequestID, State: "answered_elsewhere"})
	}
	return closedRequests, nil
}

func (s *Service) publishClosedPermissionRequests(ctx context.Context, closed []closedPermissionRequest, now time.Time) {
	if s.bus == nil {
		return
	}
	for _, c := range closed {
		// The payload holds strings only: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LivePermissionClosed{RequestID: c.RequestID, State: c.State}, "", now)
		_ = s.bus.Publish(ctx, shared.PermissionChannel(c.RequestID), ev)
	}
}

const (
	permissionReasonWithdrawn         = "withdrawn"
	permissionReasonExpired           = "expired"
	permissionReasonAnsweredElsewhere = "answered_elsewhere"
)

// An empty reason means a plain withdrawal. ok is false for an unknown reason.
func permissionWithdrawalState(reason string) (state string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "", permissionReasonWithdrawn, "cancelled":
		return "cancelled", true
	case permissionReasonExpired:
		return "expired", true
	case permissionReasonAnsweredElsewhere:
		return "answered_elsewhere", true
	}
	return "", false
}

func (s *Service) closeDuePermissionRequest(ctx context.Context, pr domain.PermissionRequest) (domain.PermissionRequest, error) {
	if pr.State != "open" {
		return pr, nil
	}
	now := s.clock.Now().UTC()
	state, reason := "", ""
	sess, err := s.sessions.GetSessionByID(ctx, pr.SessionID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return pr, err
	}
	if err == nil && sess.EndedAt != nil {
		state, reason = "cancelled", domain.PermissionReasonSessionEnded
	} else if !pr.ExpiresOn.IsZero() && !pr.ExpiresOn.After(now) {
		state, reason = "expired", "expired"
	}
	if state == "" {
		return pr, nil
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		closed, txErr := s.stores.Permissions.ClosePermissionRequest(txCtx, pr.RequestID, pr.MachineID, state, reason, now)
		if txErr != nil {
			return txErr
		}
		if !closed {
			return nil
		}
		sid, oid := pr.SessionID, pr.ID
		details, txErr := json.Marshal(permissionClosedDetails{By: domain.HumanAddressSuffix, Reason: &reason, RequestID: pr.RequestID, State: state})
		if txErr != nil {
			return fmt.Errorf("marshal permission closed details: %w", txErr)
		}
		return s.stores.Permissions.RecordAuditLog(txCtx, domain.AuditLogEntry{
			At: now, ActorKind: "service", ActorSessionID: &sid,
			Action: "permission.closed", ObjectType: "permission_request", ObjectID: &oid, Details: details,
		})
	})
	if err != nil {
		return pr, err
	}
	return s.stores.Permissions.GetPermissionRequest(ctx, pr.RequestID)
}

// Only the first delivery is recorded.
func (s *Service) markPermissionDecisionDelivered(ctx context.Context, pr domain.PermissionRequest) {
	if pr.State != "allowed" && pr.State != "denied" {
		return
	}
	_, _ = s.stores.PermissionLifecycle.MarkPermissionRequestDelivered(ctx, pr.RequestID, s.clock.Now().UTC()) // best effort: the next poll marks it
}
