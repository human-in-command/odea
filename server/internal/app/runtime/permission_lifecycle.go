package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// ConnectorActivityPermission is the optional `permission` block of an activity
// report: the tool a blocked session asks to run and what it would do.
type ConnectorActivityPermission struct {
	Tool        string
	Description string
}

// SetPermissionWaitThreshold sets how long a permission blockage must last
// before a "For You" card is created. Zero disables card creation (open cards
// still close). The default is ten minutes.
func (s *Service) SetPermissionWaitThreshold(d time.Duration) {
	s.permissionWaitThreshold = &d
}

func (s *Service) permissionWaitThresholdValue() time.Duration {
	if s.permissionWaitThreshold != nil {
		return *s.permissionWaitThreshold
	}
	return domain.PermissionWaitDefaultThreshold
}

// closedPermissionRequest identifies a permission request closed by activity,
// so the caller can wake long-polling connectors after the transaction.
type closedPermissionRequest struct {
	RequestID string
	State     string
}

// followPermissionWait reacts to an activity report inside the caller's
// transaction: it closes, creates or completes the session's permission wait
// card, and closes the session's open permission requests when the activity
// shows the session left the permission dialog. changed reports a card
// created, completed or closed.
func (s *Service) followPermissionWait(
	ctx context.Context,
	sessionID int64,
	state, detail string,
	since *time.Time,
	perm *domain.PermissionBlock,
	now time.Time,
) (closed []closedPermissionRequest, changed bool, err error) {
	changed, err = s.syncPermissionWaitCards(ctx, sessionID, state, detail, since, perm, now)
	if err != nil {
		return nil, false, err
	}
	if (state != "working" && state != "idle") || since == nil {
		return nil, changed, nil
	}
	closed, err = s.closeAnsweredPermissionRequests(ctx, sessionID, since, now)
	return closed, changed, err
}

func (s *Service) syncPermissionWaitCards(
	ctx context.Context,
	sessionID int64,
	state, detail string,
	since *time.Time,
	perm *domain.PermissionBlock,
	now time.Time,
) (changed bool, err error) {
	// Only a report that may create a card needs to be serialized: the
	// caller locks those session rows, in ascending id order, before
	// following the batch (see followConnectorActivityPermissionsInTx).
	key := domain.PermissionBlockKey(state, detail, since, perm)
	open, err := s.stores.PermissionWaits.ListOpenPermissionWaits(ctx, sessionID)
	if err != nil {
		return false, err
	}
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
	sessionID int64,
	since *time.Time,
	now time.Time,
) ([]closedPermissionRequest, error) {
	reqs, err := s.stores.PermissionLifecycle.ListOpenPermissionRequestsForSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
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

// Withdrawal reasons a connector may give when it deletes a permission request.
const (
	permissionReasonWithdrawn         = "withdrawn"
	permissionReasonExpired           = "expired"
	permissionReasonAnsweredElsewhere = "answered_elsewhere"
)

// permissionWithdrawalState maps a connector withdrawal reason to the final
// request state. An empty reason means a plain withdrawal. ok is false for an
// unknown reason.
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

// closeDuePermissionRequest closes an open request whose deadline passed or
// whose session ended, and returns the refreshed request.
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

// markPermissionDecisionDelivered records, the first time only, that a human
// decision was handed to the connector.
func (s *Service) markPermissionDecisionDelivered(ctx context.Context, pr domain.PermissionRequest) {
	if pr.State != "allowed" && pr.State != "denied" {
		return
	}
	_, _ = s.stores.PermissionLifecycle.MarkPermissionRequestDelivered(ctx, pr.RequestID, s.clock.Now().UTC()) // best effort: the next poll marks it
}
