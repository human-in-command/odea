package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// UICloseActionResult summarizes the outcome of closing or acknowledging an action via the UI.
type UICloseActionResult struct {
	ID         int64
	Type       string
	State      domain.ActionState
	Seen       bool
	FinishedAt time.Time
}

// IsPermissionWaitActionType reports whether an action type represents a permission wait card.
func IsPermissionWaitActionType(actionType string) bool {
	return strings.EqualFold(strings.TrimSpace(actionType), domain.ActionTypePermissionWait)
}

func isClosableUIActionType(actionType string) bool {
	switch actionType {
	case domain.ActionTypeSessionCompact, "compact", domain.ActionTypeSessionPermission, "permission", domain.ActionTypePermissionWait:
		return true
	default:
		return false
	}
}

func isTerminalUIActionState(state domain.ActionState) bool {
	return state == domain.ActionStateDone ||
		state == domain.ActionStateCancelled ||
		state == domain.ActionStateFailed ||
		state == domain.ActionStateRejected
}

// CloseUIAction validates and closes a manual compaction/permission action or marks a permission wait seen.
func (s *Service) CloseUIAction(ctx context.Context, actor domain.Actor, actionID int64, rawState string) (UICloseActionResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return UICloseActionResult{}, err
	}
	if actionID <= 0 {
		return UICloseActionResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "action_id must be a positive integer.", "Provide a valid action_id.")
	}
	st := domain.ActionState(strings.TrimSpace(strings.ToLower(rawState)))
	if st != domain.ActionStateDone && st != domain.ActionStateCancelled {
		return UICloseActionResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "state must be 'done' or 'cancelled'.", "Send {\"state\": \"done\"} or {\"state\": \"cancelled\"}.")
	}
	now := s.clock.Now().UTC()
	target, err := s.stores.Actions.GetUIActionForClose(ctx, actionID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return UICloseActionResult{}, domain.NotFound(apiv3.CodeNotFound, "Action not found.", "Verify action_id.")
		}
		return UICloseActionResult{}, err
	}
	// Only manual compaction requests and permission cards may be closed through this UI endpoint.
	if !isClosableUIActionType(target.Type) {
		return UICloseActionResult{}, domain.NotFound(apiv3.CodeNotFound, "Action not found.", "Verify action_id.")
	}
	if isTerminalUIActionState(target.State) {
		return UICloseActionResult{}, domain.Conflict(apiv3.CodeAlreadyResolved, "Action is already closed.", "Refresh the view.")
	}
	closedBy := strings.TrimSpace(actor.UserLogin)
	if closedBy == "" {
		closedBy = actor.Handle()
	}
	if closedBy == "" {
		closedBy = "operator"
	}
	if IsPermissionWaitActionType(target.Type) {
		// "Seen": the card leaves For You but stays open, with its command,
		// until the blockage ends; the thread keeps displaying it.
		seen, err := s.stores.Actions.MarkPermissionWaitActionSeen(ctx, actionID, closedBy, now)
		if err != nil {
			return UICloseActionResult{}, err
		}
		if !seen {
			return UICloseActionResult{}, domain.Conflict(apiv3.CodeAlreadyResolved, "Action is already seen or closed.", "Refresh the view.")
		}
		return UICloseActionResult{
			ID:    actionID,
			Type:  target.Type,
			State: domain.ActionState(domain.ActionStateRequested),
			Seen:  true,
		}, nil
	}
	closed, err := s.stores.Actions.CloseUIAction(ctx, actionID, st, now, closedBy)
	if err != nil {
		return UICloseActionResult{}, err
	}
	if !closed {
		return UICloseActionResult{}, domain.Conflict(apiv3.CodeAlreadyResolved, "Action is already closed.", "Refresh the view.")
	}
	return UICloseActionResult{
		ID:         actionID,
		Type:       target.Type,
		State:      st,
		FinishedAt: now,
	}, nil
}

// ListOpenPermissionWaitCards returns the open permission wait cards (seen or not) for ownerUserID.
func (s *Service) ListOpenPermissionWaitCards(ctx context.Context, ownerUserID int64) ([]uiports.PermissionWaitCard, error) {
	if ownerUserID <= 0 {
		return nil, nil
	}
	return s.stores.Actions.ListOpenPermissionWaitCards(ctx, ownerUserID)
}

// ListOwnedThreadOpenSessionsForPermissionWaits returns open sessions owned by ownerUserID participating in threadID.
func (s *Service) ListOwnedThreadOpenSessionsForPermissionWaits(ctx context.Context, threadID, ownerUserID int64) ([]uiports.PermissionWaitCard, error) {
	if threadID <= 0 || ownerUserID <= 0 {
		return nil, nil
	}
	return s.stores.Actions.ListOwnedThreadOpenSessionsForPermissionWaits(ctx, threadID, ownerUserID)
}
