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
	"odea/shared/apiv3"
)

type ConnectorPermissionInput struct {
	SessionID      int64
	RequestID      string
	Type           string
	Tool           string
	Input          any
	InputTruncated bool
	InputSHA256    string
	Options        []string
	Since          *time.Time
	ExpiresOn      *time.Time
}

func (s *Service) PutConnectorPermission(ctx context.Context, actor domain.Actor, in ConnectorPermissionInput) (domain.PermissionRequest, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.PermissionRequest{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may declare permission requests.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	reqID := strings.TrimSpace(in.RequestID)
	if reqID == "" || len(reqID) > 128 {
		return domain.PermissionRequest{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"request_id must be between 1 and 128 characters.",
			"Provide a valid request_id.",
			apiv3.FieldProblem{Name: "request_id", Problem: "required"},
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, in.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PermissionRequest{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", in.SessionID),
				"Verify the session identifier.",
			)
		}
		return domain.PermissionRequest{}, err
	}
	if sess.MachineID != actor.MachineID {
		return domain.PermissionRequest{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"Session belongs to another machine.",
			"Use the token of the owning machine.",
		)
	}

	now := s.clock.Now().UTC()
	since := now
	if in.Since != nil {
		since = in.Since.UTC()
	}
	expiresOn := now.Add(5 * time.Minute)
	if in.ExpiresOn != nil {
		expiresOn = in.ExpiresOn.UTC()
	}
	kind := strings.TrimSpace(in.Type)
	if kind == "" {
		kind = "tool"
	}
	inputJSON, _ := json.Marshal(in.Input)
	optsJSON, _ := json.Marshal(in.Options)

	var saved domain.PermissionRequest
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		saved, txErr = s.stores.Permissions.UpsertPermissionRequest(txCtx, domain.PermissionRequest{
			RequestID:      reqID,
			MachineID:      actor.MachineID,
			SessionID:      in.SessionID,
			Kind:           kind,
			Tool:           strings.TrimSpace(in.Tool),
			Input:          inputJSON,
			InputTruncated: in.InputTruncated,
			InputSHA256:    strings.TrimSpace(in.InputSHA256),
			Options:        optsJSON,
			Since:          since,
			ExpiresOn:      expiresOn,
			UpdatedAt:      now,
		})
		return txErr
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.PermissionRequest{}, domain.Conflict(
				apiv3.RefusalCode("different_request"),
				fmt.Sprintf("Permission request %q is already used for a different request.", reqID),
				"Use a fresh request_id per permission request.",
			)
		}
		return domain.PermissionRequest{}, err
	}
	if s.bus != nil && actor.UserID > 0 {
		// The payload holds a string and an integer: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LivePermissionRequested{RequestID: saved.RequestID, SessionID: saved.SessionID}, "", now)
		_ = s.bus.Publish(ctx, fmt.Sprintf("user_%d", actor.UserID), ev)
	}
	return saved, nil
}

// WaitPermissionAnswer long-polls PostgreSQL and EventBus for a human decision on a permission request.
func (s *Service) WaitPermissionAnswer(ctx context.Context, actor domain.Actor, requestID string, wait time.Duration) (domain.PermissionRequest, error) {
	pr, err := s.loadWaitablePermissionRequest(ctx, actor, requestID)
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	if wait < 0 {
		wait = 0
	}
	if wait > permissionWaitMax {
		wait = permissionWaitMax
	}
	pr, err = s.refreshPermissionRequest(ctx, pr)
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	if pr.State != "open" || wait == 0 || s.bus == nil {
		return pr, nil
	}
	sub, err := s.bus.Subscribe(ctx, shared.PermissionChannel(requestID))
	if err != nil {
		return domain.PermissionRequest{}, fmt.Errorf("subscribe to permission channel: %w", err)
	}
	defer func() { _ = sub.Close() }()

	// Re-check after subscribing.
	pr, err = s.stores.Permissions.GetPermissionRequest(ctx, requestID)
	if err != nil {
		return pr, err
	}
	if pr, err = s.refreshPermissionRequest(ctx, pr); err != nil || pr.State != "open" {
		return pr, err
	}
	return s.pollPermissionAnswer(ctx, requestID, wait, sub, pr)
}

func (s *Service) loadWaitablePermissionRequest(ctx context.Context, actor domain.Actor, requestID string) (domain.PermissionRequest, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.PermissionRequest{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may wait for permission answers.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	pr, err := s.stores.Permissions.GetPermissionRequest(ctx, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PermissionRequest{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Permission request %q was not found.", requestID),
				"Verify the permission request identifier.",
			)
		}
		return domain.PermissionRequest{}, err
	}
	if pr.MachineID != actor.MachineID {
		return domain.PermissionRequest{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"Permission request belongs to another machine.",
			"Authenticate with the owning machine token.",
		)
	}
	return pr, nil
}

// refreshPermissionRequest closes a request that is due or whose session
// ended (the connector learns it here), then marks a human decision as delivered.
func (s *Service) refreshPermissionRequest(ctx context.Context, pr domain.PermissionRequest) (domain.PermissionRequest, error) {
	cur, err := s.closeDuePermissionRequest(ctx, pr)
	if err != nil {
		return cur, err
	}
	s.markPermissionDecisionDelivered(ctx, cur)
	return cur, nil
}

func (s *Service) pollPermissionAnswer(ctx context.Context, requestID string, wait time.Duration, sub ports.Subscription, pr domain.PermissionRequest) (domain.PermissionRequest, error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return pr, nil
		case <-timer.C:
			cur, err := s.stores.Permissions.GetPermissionRequest(ctx, requestID)
			if err != nil {
				return pr, nil
			}
			return s.refreshPermissionRequest(ctx, cur)
		case _, ok := <-sub.Events():
			if !ok {
				return pr, nil
			}
			var err error
			pr, err = s.stores.Permissions.GetPermissionRequest(ctx, requestID)
			if err != nil {
				return domain.PermissionRequest{}, err
			}
			if pr, err = s.refreshPermissionRequest(ctx, pr); err != nil {
				return domain.PermissionRequest{}, err
			}
			if pr.State != "open" {
				return pr, nil
			}
		}
	}
}

const permissionWaitMax = 25 * time.Second

// DecidePermission records an owner decision on an open permission request and wakes waiting connectors.
// requestRef may be either the opaque request_id or the numeric permission row ID used by the UI.
func (s *Service) DecidePermission(ctx context.Context, actor domain.Actor, requestRef, decision, reason, inputSHA256 string) (domain.PermissionRequest, error) {
	pr, err := s.loadDecidablePermission(ctx, actor, requestRef)
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	now := s.clock.Now().UTC()
	dec := strings.ToLower(strings.TrimSpace(decision))
	sha := strings.TrimSpace(inputSHA256)
	trimmedReason := domain.NormalizePermissionReason(reason)
	state, err := s.checkPermissionAnswerable(ctx, actor, pr, dec, sha, now)
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	updated, err := s.applyPermissionDecision(ctx, actor, pr, state, dec, trimmedReason, sha, now)
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	s.publishPermissionDecided(ctx, updated, actor.UserID, now)
	return updated, nil
}

// publishPermissionDecided wakes the waiting connector and refreshes the owner's open screens,
// so a thread view clears an answered permission card without a reload.
func (s *Service) publishPermissionDecided(ctx context.Context, updated domain.PermissionRequest, ownerUserID int64, now time.Time) {
	if s.bus == nil {
		return
	}
	// The payload holds strings only: it cannot fail to encode.
	event, _ := ports.NewEvent(domain.LivePermissionDecided{
		RequestID: updated.RequestID, State: updated.State, Decision: updated.Decision,
	}, "", now)
	_ = s.bus.Publish(ctx, shared.PermissionChannel(updated.RequestID), event)
	if ownerUserID > 0 {
		_ = s.bus.Publish(ctx, fmt.Sprintf("user_%d", ownerUserID), event)
	}
}

func (s *Service) loadDecidablePermission(ctx context.Context, actor domain.Actor, requestRef string) (domain.PermissionRequest, error) {
	if !actor.IsAuthenticated() || actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return domain.PermissionRequest{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Human operator authentication is required to answer permission requests.",
			"Authenticate as the owning human operator via the web interface.",
		)
	}
	pr, err := s.stores.Permissions.GetPermissionRequest(ctx, requestRef)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PermissionRequest{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Permission request %q was not found.", requestRef),
				"Verify the permission request identifier.",
			)
		}
		return domain.PermissionRequest{}, err
	}
	ownerUserID, err := s.stores.Permissions.GetPermissionOwner(ctx, pr.RequestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PermissionRequest{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Permission request %q was not found.", requestRef),
				"Verify the permission request identifier.",
			)
		}
		return domain.PermissionRequest{}, err
	}
	if ownerUserID != actor.UserID {
		return domain.PermissionRequest{}, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Permission request %q was not found.", requestRef),
			"Verify the permission request identifier.",
		)
	}
	return pr, nil
}

func (s *Service) checkPermissionAnswerable(ctx context.Context, actor domain.Actor, pr domain.PermissionRequest, dec, sha string, now time.Time) (string, error) {
	if pr.State != "open" {
		s.recordPermissionRefusal(ctx, actor, pr, dec, sha, now, string(apiv3.CodeAlreadyDecided), false)
		return "", domain.Conflict(
			apiv3.CodeAlreadyDecided,
			fmt.Sprintf("Permission request %q is no longer open.", pr.RequestID),
			"Reload the permission request state.",
		)
	}
	if !pr.ExpiresOn.IsZero() && !pr.ExpiresOn.After(now) {
		s.recordPermissionRefusal(ctx, actor, pr, dec, sha, now, string(apiv3.CodeExpired), true)
		return "", domain.Conflict(
			apiv3.CodeExpired,
			fmt.Sprintf("Permission request %q has expired.", pr.RequestID),
			"Answer in the session terminal.",
		)
	}
	var state string
	switch dec {
	case "allow":
		state = "allowed"
	case "deny":
		state = "denied"
	default:
		s.recordPermissionRefusal(ctx, actor, pr, dec, sha, now, string(apiv3.CodeInvalidField), false)
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Decision must be 'allow' or 'deny'.",
			"Provide 'allow' or 'deny'.",
			apiv3.FieldProblem{Name: "decision", Problem: "must be allow or deny"},
		)
	}
	if sha == "" || pr.InputSHA256 == "" || sha != pr.InputSHA256 {
		s.recordPermissionRefusal(ctx, actor, pr, dec, sha, now, string(apiv3.CodeInputChanged), false)
		return "", domain.Conflict(
			apiv3.CodeInputChanged,
			"Permission input digest is missing or no longer matches what was displayed.",
			"Reload the request and review the command before answering.",
		)
	}
	if state == "allowed" && pr.InputTruncated {
		s.recordPermissionRefusal(ctx, actor, pr, dec, sha, now, string(apiv3.CodeInputTruncated), false)
		return "", domain.Conflict(
			apiv3.CodeInputTruncated,
			"A truncated tool input cannot be allowed remotely.",
			"Answer in the session terminal, or deny.",
		)
	}
	return state, nil
}

func (s *Service) recordPermissionRefusal(ctx context.Context, actor domain.Actor, pr domain.PermissionRequest, dec, sha string, now time.Time, refusalCode string, closeExpired bool) {
	detailsRaw, _ := json.Marshal(permissionRefusedDetails{
		Decision:        dec,
		InputSHA256:     pr.InputSHA256,
		InputSHA256Seen: sha,
		Refusal:         refusalCode,
		RequestID:       pr.RequestID,
		SessionID:       pr.SessionID,
		Tool:            pr.Tool,
	})
	_ = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.recordPermissionRefusalInTx(txCtx, actor, pr, detailsRaw, now, closeExpired)
	})
}

func (s *Service) recordPermissionRefusalInTx(txCtx context.Context, actor domain.Actor, pr domain.PermissionRequest, detailsRaw []byte, now time.Time, closeExpired bool) error {
	userID := actor.UserID
	sessID := pr.SessionID
	objID := pr.ID
	if err := s.stores.Permissions.RecordAuditLog(txCtx, domain.AuditLogEntry{
		At:               now,
		ActorKind:        "user",
		ActorUserID:      &userID,
		ActorSessionID:   &sessID,
		OnBehalfOfUserID: &userID,
		Action:           "permission.answer_refused",
		ObjectType:       "permission_request",
		ObjectID:         &objID,
		Details:          detailsRaw,
	}); err != nil {
		return err
	}
	if !closeExpired {
		return nil
	}
	closed, closeErr := s.stores.Permissions.ClosePermissionRequest(txCtx, pr.RequestID, pr.MachineID, "expired", "expired", now)
	if closeErr != nil {
		return closeErr
	}
	if !closed {
		return nil
	}
	closeDetails, _ := json.Marshal(permissionClosedDetails{By: "server", RequestID: pr.RequestID, State: "expired"})
	return s.stores.Permissions.RecordAuditLog(txCtx, domain.AuditLogEntry{
		At:               now,
		ActorKind:        "service",
		ActorSessionID:   &sessID,
		OnBehalfOfUserID: &userID,
		Action:           "permission.closed",
		ObjectType:       "permission_request",
		ObjectID:         &objID,
		Details:          closeDetails,
	})
}

func (s *Service) applyPermissionDecision(ctx context.Context, actor domain.Actor, pr domain.PermissionRequest, state, dec, trimmedReason, sha string, now time.Time) (domain.PermissionRequest, error) {
	var updated domain.PermissionRequest
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		u, txErr := s.decidePermissionInTx(txCtx, actor, pr, state, dec, trimmedReason, sha, now)
		updated = u
		return txErr
	})
	if err != nil {
		return domain.PermissionRequest{}, err
	}
	return updated, nil
}

func (s *Service) decidePermissionInTx(txCtx context.Context, actor domain.Actor, pr domain.PermissionRequest, state, dec, trimmedReason, sha string, now time.Time) (domain.PermissionRequest, error) {
	updated, txErr := s.stores.Permissions.DecidePermissionRequest(txCtx, pr.RequestID, state, dec, trimmedReason, actor.Handle(), now)
	if errors.Is(txErr, domain.ErrConflict) {
		return domain.PermissionRequest{}, domain.Conflict(
			apiv3.CodeAlreadyDecided,
			fmt.Sprintf("Permission request %q is no longer open.", pr.RequestID),
			"Reload the permission request state.",
		)
	}
	if txErr != nil {
		return domain.PermissionRequest{}, txErr
	}
	detailsRaw, _ := json.Marshal(permissionAnsweredDetails{
		Decision:        dec,
		InputSHA256:     updated.InputSHA256,
		InputSHA256Seen: sha,
		Reason:          trimmedReason,
		RequestID:       updated.RequestID,
		SessionID:       updated.SessionID,
		State:           state,
		Tool:            updated.Tool,
	})
	userID := actor.UserID
	sessID := updated.SessionID
	objID := updated.ID
	return updated, s.stores.Permissions.RecordAuditLog(txCtx, domain.AuditLogEntry{
		At:               now,
		ActorKind:        "user",
		ActorUserID:      &userID,
		ActorSessionID:   &sessID,
		OnBehalfOfUserID: &userID,
		Action:           "permission.answered",
		ObjectType:       "permission_request",
		ObjectID:         &objID,
		Details:          detailsRaw,
	})
}

func (s *Service) DeleteConnectorPermission(ctx context.Context, actor domain.Actor, requestID, reason string) error {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may close permission requests.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	state, ok := permissionWithdrawalState(reason)
	if !ok {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unknown withdrawal reason %q.", strings.TrimSpace(reason)),
			"Use one of: withdrawn, expired, answered_elsewhere.",
			apiv3.FieldProblem{Name: "reason", Problem: "must be withdrawn, expired or answered_elsewhere"},
		)
	}
	trimmedReason := strings.ToLower(strings.TrimSpace(reason))
	now := s.clock.Now().UTC()
	var ownerUserID int64
	if err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		pr, getErr := s.stores.Permissions.GetPermissionRequest(txCtx, requestID)
		if getErr != nil {
			if errors.Is(getErr, domain.ErrNotFound) {
				return permissionNotFound(requestID)
			}
			return getErr
		}
		if pr.MachineID != actor.MachineID {
			// Never reveal a request that belongs to another machine.
			return permissionNotFound(requestID)
		}
		closed, err := s.stores.Permissions.ClosePermissionRequest(txCtx, requestID, actor.MachineID, state, trimmedReason, now)
		if err != nil {
			return err
		}
		if closed {
			owner, ownerErr := s.stores.Permissions.GetPermissionOwner(txCtx, requestID)
			if ownerErr != nil {
				// Roll the close back rather than publish without the owner's screens.
				return ownerErr
			}
			ownerUserID = owner
			var (
				sessIDPtr  *int64
				objIDPtr   *int64
				ownerIDPtr *int64
			)
			if getErr == nil {
				sid := pr.SessionID
				oid := pr.ID
				sessIDPtr = &sid
				objIDPtr = &oid
			}
			if actor.UserID > 0 {
				uid := actor.UserID
				ownerIDPtr = &uid
			}
			detailsRaw, _ := json.Marshal(permissionClosedDetails{By: "connector", Reason: &trimmedReason, RequestID: requestID, State: state})
			if err := s.stores.Permissions.RecordAuditLog(txCtx, domain.AuditLogEntry{
				At:               now,
				ActorKind:        "service",
				ActorSessionID:   sessIDPtr,
				OnBehalfOfUserID: ownerIDPtr,
				Action:           "permission.closed",
				ObjectType:       "permission_request",
				ObjectID:         objIDPtr,
				Details:          detailsRaw,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s.publishPermissionClosed(ctx, requestID, state, ownerUserID, now)
	return nil
}

// publishPermissionClosed tells the connector and, when the owner is known, the owner's open screens
// that a permission request was closed without an answer.
func (s *Service) publishPermissionClosed(ctx context.Context, requestID, state string, ownerUserID int64, now time.Time) {
	if s.bus == nil {
		return
	}
	// The payload holds strings only: it cannot fail to encode.
	event, _ := ports.NewEvent(domain.LivePermissionClosed{RequestID: requestID, State: state}, "", now)
	_ = s.bus.Publish(ctx, shared.PermissionChannel(requestID), event)
	if ownerUserID > 0 {
		_ = s.bus.Publish(ctx, fmt.Sprintf("user_%d", ownerUserID), event)
	}
}

func permissionNotFound(requestID string) error {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Permission request %q was not found.", requestID),
		"Verify the permission request identifier.",
	)
}
