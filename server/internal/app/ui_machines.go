package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// LookupInstallCodeMachine verifies an optional target machine for an
// installation code and returns its ID when eligible.
func (s *UIService) LookupInstallCodeMachine(ctx context.Context, actor domain.Actor, machineName string) (*int64, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	mName := strings.TrimSpace(machineName)
	if mName == "" {
		return nil, nil
	}
	lookup, err := s.repo.LookupMachineForInstallCode(ctx, userID, mName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Verify the machine name.")
		}
		return nil, err
	}
	if lookup.IsOperator {
		return nil, domain.OperatorEntryNotEnrollable()
	}
	now := s.clock.Now().UTC()
	if refusal := lookup.Return.Check(now); refusal != nil {
		return nil, refusal
	}
	id := lookup.ID
	return &id, nil
}

// CreateInstallationCode records a new one-time installation code hash for the operator.
func (s *UIService) CreateInstallationCode(ctx context.Context, actor domain.Actor, codeHash string, machineID *int64, now time.Time, expiresAt time.Time) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	createdBy := actor.UserLogin
	if createdBy == "" {
		createdBy = "operator"
	}
	return s.repo.CreateInstallationCode(ctx, userID, codeHash, machineID, now, createdBy, expiresAt)
}

// ListActiveOwnedMachineIDs lists non-retired machine IDs owned by ownerUserID.
func (s *UIService) ListActiveOwnedMachineIDs(ctx context.Context, ownerUserID int64) ([]int64, error) {
	return s.repo.ListActiveOwnedMachineIDs(ctx, ownerUserID)
}

// SetToolAccountLaunchWeight validates and persists the launch share weight for an account's provider.
func (s *UIService) SetToolAccountLaunchWeight(ctx context.Context, actor domain.Actor, accountID int64, rawWeight string) (string, domain.LaunchWeight, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return "", "", err
	}
	weight, refusal := domain.ParseLaunchWeight(rawWeight)
	if refusal != nil {
		return "", "", refusal
	}
	provider, err := s.repo.SetToolAccountLaunchWeight(ctx, accountID, userID, weight, s.clock.Now().UTC())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", "", domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
		}
		return "", "", err
	}
	return provider, weight, nil
}

// EnsureReconnectTable ensures the reconnect_streams table and columns exist.
func (s *UIService) EnsureReconnectTable(ctx context.Context) error {
	return s.repo.EnsureReconnectTable(ctx)
}

// ListUIReconnects returns recent reconnect streams owned by the authenticated operator.
func (s *UIService) ListUIReconnects(ctx context.Context, actor domain.Actor) ([]ports.UIReconnectRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.repo.ListUIReconnects(ctx, userID)
}

// ListOwnedHandoffIDs returns the subset of handoffIDs owned by viewerUserID.
func (s *UIService) ListOwnedHandoffIDs(ctx context.Context, viewerUserID int64, handoffIDs []int64) (map[int64]bool, error) {
	if viewerUserID <= 0 || len(handoffIDs) == 0 {
		return map[int64]bool{}, nil
	}
	return s.repo.ListOwnedHandoffIDs(ctx, handoffIDs, viewerUserID)
}

// GetUIHandoffNote reads a handoff note visible to the authenticated operator.
func (s *UIService) GetUIHandoffNote(ctx context.Context, actor domain.Actor, handoffID int64) (ports.UIHandoffNoteRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return ports.UIHandoffNoteRow{}, err
	}
	row, err := s.repo.GetUIHandoffNote(ctx, handoffID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ports.UIHandoffNoteRow{}, domain.NotFound(apiv3.CodeNotFound, "Handoff not found.", "Verify handoff_id.")
		}
		return ports.UIHandoffNoteRow{}, err
	}
	return row, nil
}

// SetUISessionRole validates and updates the role label of a session owned by the operator.
func (s *UIService) SetUISessionRole(ctx context.Context, actor domain.Actor, sessionID int64, rawRole string) (code string, role string, err error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return "", "", err
	}
	role = strings.TrimSpace(rawRole)
	if role == "" || len(role) > 60 || strings.ContainsAny(role, "\r\n") {
		return "", "", domain.InvalidInput(apiv3.CodeInvalidField, "Role must be a single line between 1 and 60 characters.", "Provide a valid role.")
	}
	code, err = s.repo.UpdateUISessionRole(ctx, sessionID, userID, role)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", "", domain.NotFound(apiv3.CodeUnknownSession, "Session not found.", "Verify session_id.")
		}
		return "", "", err
	}
	return code, role, nil
}

// EnsureHumanAgent returns or creates the human agent row for actor.
func (s *UIService) EnsureHumanAgent(ctx context.Context, actor domain.Actor) (int64, string, error) {
	return s.repo.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin)
}
