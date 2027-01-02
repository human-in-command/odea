package messaging

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) postPinnedDocReminder(txCtx context.Context, thread domain.Thread, writer domain.ConductAuthor, now time.Time) *domain.ConductReminder {
	if s.stores.Reminders == nil {
		return nil
	}
	stale, pinned, err := s.stalePinnedDocs(txCtx, thread.ID, writer, now)
	if err != nil || pinned == 0 {
		return nil
	}
	if len(stale) == 0 {
		s.resolvePinnedDocReminders(txCtx, thread, writer, now)
		return nil
	}
	participants, err := s.stores.ParticipantReads.ListParticipants(txCtx, thread.ID)
	if err != nil || !domain.WritesAsThreadPilot(thread, participants, writer) {
		return nil
	}
	return domain.PinnedDocStaleReminder(thread.ID, stale)
}

func (s *Service) stalePinnedDocs(ctx context.Context, threadID int64, reader domain.ConductAuthor, now time.Time) ([]domain.PinnedDocFreshness, int, error) {
	docs, err := s.stores.Reminders.ListPinnedDocFreshness(ctx, threadID, lineSessionID(reader.AgentID), lineSessionID(reader.SessionID))
	if err != nil {
		return nil, 0, err
	}
	var stale []domain.PinnedDocFreshness
	for _, doc := range docs {
		freshSince := doc.FreshSince()
		if !domain.PinnedDocIsOldEnough(freshSince, now) {
			continue
		}
		messagesSince, err := s.stores.Conduct.CountNonSystemMessagesSince(ctx, threadID, freshSince)
		if err != nil {
			return nil, 0, err
		}
		if domain.PinnedDocIsStale(freshSince, messagesSince, now) {
			stale = append(stale, doc)
		}
	}
	return stale, len(docs), nil
}

func (s *Service) resolvePinnedDocReminders(ctx context.Context, thread domain.Thread, writer domain.ConductAuthor, now time.Time) {
	if s.conductRepo == nil {
		return
	}
	err := s.conductRepo.ResolveThreadReminders(ctx, thread.ID, domain.ConductRulePinnedDocStale,
		now.Add(-domain.ConductFollowWindowGoalStale), domain.ConductEventRecord{
			At:        now,
			AgentID:   writer.AgentID,
			SessionID: writer.SessionID,
			ThreadID:  shared.OptionalPositiveInt64(thread.ID),
		})
	if err != nil {
		slog.WarnContext(ctx, "pinned document reminders not resolved",
			slog.Int64("thread", thread.ID), slog.Any("error", err))
	}
}
