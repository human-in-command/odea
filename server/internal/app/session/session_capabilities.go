package session

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type SessionCapabilitiesSnapshot struct {
	Row               sessionports.SessionCapabilitiesRow
	Account           sessionports.SessionToolAccountSummary
	HasAccount        bool
	DeclaredModelsRaw []sessionports.InstallationDeclaredModelsRow
	Quotas            []sessionports.SessionQuotaRow
	Launched          []sessionports.SessionLaunchedActionRow
	Seat              *sessionports.SessionSeatRow
}

// GetSessionCapabilitiesSnapshot is sealed across users, platform admins included.
func (s *Service) GetSessionCapabilitiesSnapshot(
	ctx context.Context,
	actor domain.Actor,
	sessionID int64,
) (SessionCapabilitiesSnapshot, error) {
	if !actor.IsAuthenticated() {
		return SessionCapabilitiesSnapshot{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Provide a valid session, machine, or operator credential.",
		)
	}

	row, err := s.stores.Capabilities.GetSessionCapabilitiesRow(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return SessionCapabilitiesSnapshot{}, unknownSessionError(sessionID)
		}
		return SessionCapabilitiesSnapshot{}, err
	}

	// Hide sessions belonging to another user (404, no enumeration), even for platform admins.
	if row.OwnerUserID > 0 && actor.UserID > 0 && row.OwnerUserID != actor.UserID {
		return SessionCapabilitiesSnapshot{}, unknownSessionError(sessionID)
	}

	acc, hasAcc, accErr := s.stores.Capabilities.ResolveSessionToolAccount(
		ctx,
		row.ToolAccountID,
		row.OwnerUserID,
		domain.ProviderOfTool(row.AgentType),
	)
	if accErr != nil {
		acc = sessionports.SessionToolAccountSummary{}
		hasAcc = false
	}

	modelsRaw, mErr := s.stores.Capabilities.ListInstallationDeclaredModelsRaw(ctx, row.MachineID)
	if mErr != nil {
		modelsRaw = nil
	}

	var quotas []sessionports.SessionQuotaRow
	if hasAcc && acc.ID > 0 {
		quotas, err = s.stores.Capabilities.ListToolAccountQuotas(ctx, acc.ID)
		if err != nil {
			return SessionCapabilitiesSnapshot{}, err
		}
	}

	launched, err := s.stores.Capabilities.ListSessionLaunchedActions(ctx, row.SessionID)
	if err != nil {
		return SessionCapabilitiesSnapshot{}, err
	}

	var visibleSeat *sessionports.SessionSeatRow
	if actor.Kind == domain.ActorOperator || actor.Kind == domain.ActorSession {
		if seatRow, seatErr := s.stores.Capabilities.GetSessionSeat(ctx, row.SessionID, actor); seatErr != nil {
			return SessionCapabilitiesSnapshot{}, seatErr
		} else if seatRow != nil && seatRow.Audience.Includes(actor) {
			visibleSeat = seatRow
		}
	}

	return SessionCapabilitiesSnapshot{
		Row:               row,
		Account:           acc,
		HasAccount:        hasAcc && acc.ID > 0,
		DeclaredModelsRaw: modelsRaw,
		Quotas:            quotas,
		Launched:          launched,
		Seat:              visibleSeat,
	}, nil
}

func unknownSessionError(sessionID int64) error {
	return domain.NotFound(
		apiv3.CodeUnknownSession,
		fmt.Sprintf("Unknown session %d.", sessionID),
		"List live sessions with GET /api/v3/machines.",
	).WithResource("session", sessionID)
}
