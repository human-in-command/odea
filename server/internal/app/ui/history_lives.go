package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) ListLifeSessions(ctx context.Context, userID int64, since, until time.Time) ([]domain.LifeSession, error) {
	return s.stores.HistoryLives.ListLifeSessions(ctx, userID, since, until)
}

func (s *Service) BuildSessionLives(ctx context.Context, userID int64, sessions []domain.LifeSession, since, until time.Time) ([]domain.SessionLife, error) {
	if len(sessions) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(sessions))
	for _, sess := range sessions {
		ids = append(ids, sess.ID)
	}
	handoffs, err := s.stores.HistoryLives.ListLifeHandoffs(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	resumes, err := s.stores.HistoryLives.ListLifeResumes(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	efforts, err := s.stores.HistoryLives.ListLifeEfforts(ctx, ids, since, until)
	if err != nil {
		return nil, err
	}
	return domain.BuildSessionLives(sessions, handoffs, resumes, efforts), nil
}
