package session

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) GetSession(ctx context.Context, actor domain.Actor, sessionID int64) (domain.SessionDetail, error) {
	if !actor.IsAuthenticated() {
		return domain.SessionDetail{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Provide a valid machine token or interface session.",
		)
	}
	detail, err := s.stores.Queries.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier and retry.",
			).WithResource("session", sessionID)
		}
		return domain.SessionDetail{}, err
	}
	if actor.Kind == domain.ActorOperator {
		if !domain.CanReadWorkingResource(domain.WorkingReadProjectWork, domain.WorkingReadRelation{
			Owner: detail.OwnerUserID > 0 && detail.OwnerUserID == actor.UserID,
		}) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier and retry.",
			).WithResource("session", sessionID)
		}
	} else if detail.MachineID != actor.MachineID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot access a session belonging to another machine.",
			"Use a credential for the owning machine or an operator account.",
		)
	}
	if s.launchOrigins != nil {
		if origins, origErr := s.launchOrigins.ListSessionLaunchOrigins(ctx, []int64{detail.ID}, actor.SessionID); origErr != nil {
			return domain.SessionDetail{}, origErr
		} else if reading, ok := origins[detail.ID]; ok {
			detail.StructureOrigin = reading.ShownTo(actor)
		}
	}
	return detail, nil
}

func (s *Service) ListConnectorSessions(ctx context.Context, actor domain.Actor) ([]domain.SessionDetail, error) {
	if actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"A machine token is required to list connector sessions.",
			"Authenticate with X-Odea-Token from an enrolled machine.",
		)
	}
	return s.stores.Queries.ListActiveSessions(ctx, domain.SessionFilter{
		MachineID: actor.MachineID,
	})
}

func (s *Service) ListSessions(ctx context.Context, actor domain.Actor) ([]domain.SessionDetail, error) {
	if !actor.IsAuthenticated() {
		return nil, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required to list sessions.",
			"Provide a valid machine token or interface session.",
		)
	}
	if actor.UserID <= 0 {
		return []domain.SessionDetail{}, nil
	}
	list, err := s.stores.Queries.ListActiveSessions(ctx, domain.SessionFilter{
		OwnerUserID: actor.UserID,
	})
	if err != nil || s.launchOrigins == nil || len(list) == 0 {
		return list, err
	}
	ids := make([]int64, len(list))
	for index := range list {
		ids[index] = list[index].ID
	}
	origins, origErr := s.launchOrigins.ListSessionLaunchOrigins(ctx, ids, actor.SessionID)
	if origErr != nil {
		return nil, origErr
	}
	for index := range list {
		if reading, ok := origins[list[index].ID]; ok {
			list[index].StructureOrigin = reading.ShownTo(actor)
		}
	}
	return list, nil
}
