package messaging

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) ListStructureOrigins(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadOrigins, error) {
	if s.stores.StructureOrigins == nil {
		return domain.ThreadOrigins{}, nil
	}
	readings, err := s.stores.StructureOrigins.ListStructureOrigins(ctx, threadID, actor.SessionID)
	if err != nil {
		return domain.ThreadOrigins{}, domain.Unavailable(err)
	}
	agreements, err := s.stores.StructureOrigins.ListOriginAgreements(ctx, threadID, actor.SessionID)
	if err != nil {
		return domain.ThreadOrigins{}, domain.Unavailable(err)
	}
	shown := domain.OriginsShownTo(readings, actor)
	shown.ShowAgreements(agreements, actor)
	return shown, nil
}

func (s *Service) IsThreadCrewAudience(ctx context.Context, actor domain.Actor, threadID int64) (bool, error) {
	if s.stores.StructureOrigins != nil {
		audience, err := s.stores.StructureOrigins.GetThreadCrewAudience(ctx, threadID, actor.SessionID)
		if err != nil {
			return false, domain.Unavailable(err)
		}
		return audience != nil && audience.Includes(actor), nil
	}
	if s.stores.PlanWakeups != nil {
		audience, activeCrew, err := s.stores.PlanWakeups.FindThreadCrewAudience(ctx, threadID, actor.SessionID)
		if err != nil {
			return false, domain.Unavailable(err)
		}
		if !activeCrew {
			audience.HoldsSeat = false
		}
		return audience.Includes(actor), nil
	}
	return false, nil
}

func (s *Service) GetThreadCrew(ctx context.Context, actor domain.Actor, threadID int64) (*domain.ThreadCrew, error) {
	if s.stores.StructureOrigins == nil {
		return nil, nil
	}
	audience, err := s.stores.StructureOrigins.GetThreadCrewAudience(ctx, threadID, actor.SessionID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if audience == nil || !audience.Includes(actor) {
		return nil, nil
	}
	crew, err := s.stores.StructureOrigins.GetThreadCrew(ctx, threadID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	return crew, nil
}

func (s *Service) ListEscalatedRequestOrigins(ctx context.Context, actor domain.Actor, messageIDs []int64) (map[int64]domain.StructureOrigin, error) {
	if s.stores.StructureOrigins == nil || len(messageIDs) == 0 {
		return nil, nil
	}
	readings, err := s.stores.StructureOrigins.ListEscalatedRequestOrigins(ctx, messageIDs, actor.SessionID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	out := make(map[int64]domain.StructureOrigin, len(readings))
	for msgID, reading := range readings {
		if reading.Audience.Includes(actor) {
			out[msgID] = reading.Origin
		}
	}
	return out, nil
}
