package messaging

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) announceSeatRequest(ctx context.Context, messageID, statusID int64, now time.Time) error {
	if s.stores.SeatRequests == nil {
		return nil
	}
	wait, isOfSeat, err := s.stores.SeatRequests.FindSeatRequestWait(ctx, statusID)
	if err != nil || !isOfSeat {
		return err
	}
	if refusal := wait.CheckAnnouncement(messageID); refusal != nil {
		return refusal
	}
	return s.stores.SeatRequests.RestartSeatRequest(ctx, statusID, now)
}

func (s *Service) seatRequestsReminder(ctx context.Context, actor domain.Actor, writtenIn int64) ([]domain.ConductReminder, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || s.stores.SeatRequests == nil {
		return nil, nil
	}
	requests, err := s.stores.SeatRequests.ListOpenSeatRequests(ctx, actor.SessionID)
	return domain.SeatRequestsReminder(requests, writtenIn), err
}

func (s *Service) withSeatReminders(ctx context.Context, actor domain.Actor, detail domain.ThreadDetail) domain.ThreadDetail {
	reminders, err := s.seatRequestsReminder(ctx, actor, detail.ID)
	if err != nil && s.logger != nil {
		s.logger.Warn("requests of the seat not reminded", slog.Int64("thread_id", detail.ID), slog.Any("error", err))
	}
	detail.Reminders = reminders
	return detail
}
