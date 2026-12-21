package session

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// ListGuestMessageMeta returns message authorship and event metadata for guest views.
func (s *Service) ListGuestMessageMeta(ctx context.Context, messageIDs []int64) ([]sessionports.GuestMessageMetaRow, error) {
	if len(messageIDs) == 0 {
		return nil, nil
	}
	return s.stores.Support.ListGuestMessageMeta(ctx, messageIDs)
}

// ListActiveToolOutages returns active disconnected tool notices for the given machines.
func (s *Service) ListActiveToolOutages(ctx context.Context, machineIDs []int64, now time.Time) ([]domain.ToolOutage, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	rows, err := s.stores.Support.ListActiveToolOutages(ctx, machineIDs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ToolOutage, 0, len(rows))
	for _, row := range rows {
		refSince := row.Since
		if refSince == nil {
			updatedAt := row.UpdatedAt
			refSince = &updatedAt
		}
		normTool := strings.ToLower(strings.TrimSpace(row.Tool))
		out = append(out, domain.ToolOutage{
			MachineID: row.MachineID,
			Machine:   row.MachineName,
			Tool:      normTool,
			Since:     refSince,
			Text:      domain.FormatToolOutageText(normTool, row.MachineName, refSince, now),
		})
	}
	return out, nil
}

// RequestedSessionLevels parses the launch level requested for each spawned session.
func (s *Service) RequestedSessionLevels(ctx context.Context, sessionIDs []int64) (map[int64]string, error) {
	out := make(map[int64]string)
	if len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := s.stores.Support.ListSessionSpawnParameters(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if level := domain.ParseActionLaunchLevel(row.Parameters); level != "" {
			out[row.SessionID] = level
		}
	}
	return out, nil
}

// ListCandidateOpenSessions returns open sessions owned by ownerUserID eligible for threadID.
func (s *Service) ListCandidateOpenSessions(ctx context.Context, ownerUserID, threadID int64) ([]sessionports.CandidateOpenSessionRow, error) {
	return s.stores.Candidates.ListCandidateOpenSessions(ctx, ownerUserID, threadID)
}

// ListCandidateIdleAgents returns idle non-human agents owned by ownerUserID eligible for threadID.
func (s *Service) ListCandidateIdleAgents(ctx context.Context, ownerUserID, threadID int64) ([]sessionports.CandidateIdleAgentRow, error) {
	return s.stores.Candidates.ListCandidateIdleAgents(ctx, ownerUserID, threadID)
}

// GetServedWelcome returns the welcome sheet delivered to sessionID after checking caller access.
func (s *Service) GetServedWelcome(ctx context.Context, actor domain.Actor, sessionID int64) (sessionports.ServedWelcomeRow, error) {
	if actor.Kind == domain.ActorSession && actor.SessionID != sessionID {
		return sessionports.ServedWelcomeRow{}, domain.Forbidden(
			"other_session",
			"A session can only read its own served welcome sheet.",
			"Use your own session ID.",
		)
	}
	if actor.Kind != domain.ActorSession && !actor.CanAdmin() {
		ownerID, err := s.stores.Candidates.GetSessionOwnerUserID(ctx, sessionID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return sessionports.ServedWelcomeRow{}, domain.NotFound(
					apiv3.CodeUnknownSession,
					"Session was not found.",
					"Verify the session identifier.",
				)
			}
			return sessionports.ServedWelcomeRow{}, err
		}
		if ownerID != actor.UserID {
			return sessionports.ServedWelcomeRow{}, domain.Forbidden(
				apiv3.CodeAccessDenied,
				"You do not have access to this session's served welcome sheet.",
				"Use a session belonging to your account.",
			)
		}
	}

	row, err := s.stores.Support.GetServedWelcome(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return sessionports.ServedWelcomeRow{}, domain.NotFound(
				"welcome_not_served",
				"No served welcome sheet has been recorded for this session.",
				"The connector pushes the served welcome sheet at session startup.",
			)
		}
		return sessionports.ServedWelcomeRow{}, err
	}
	return row, nil
}

// GetUserDisplayName returns the display name or login for userID, or "" when userID <= 0 or absent.
func (s *Service) GetUserDisplayName(ctx context.Context, userID int64) (string, error) {
	if userID <= 0 {
		return "", nil
	}
	return s.stores.Support.GetUserDisplayName(ctx, userID)
}
