package messaging

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type failingGoalReminders struct {
	messagingports.GovernanceConductRepository
}

func (failingGoalReminders) CountNonSystemMessagesSince(context.Context, int64, time.Time) (int, error) {
	return domain.DefaultGoalStaleMessages, nil
}

func (failingGoalReminders) CountGoalRemindersSince(context.Context, int64, time.Time) (int, error) {
	return 0, errors.New("count failed")
}

func (failingGoalReminders) AnsweredAuthorType(context.Context, int64, *int64) (string, error) {
	return "", nil
}

func (failingGoalReminders) ListPinnedDocFreshness(context.Context, int64, int64, int64) ([]domain.PinnedDocFreshness, error) {
	return nil, nil
}

func TestThreadGoalStateWarnsWhenRemindersCannotBeCounted(t *testing.T) {
	t.Parallel()
	var logs strings.Builder
	repo := failingGoalReminders{}
	h := &Handler{}
	h.deps.Messaging = messagingapp.NewService(nil, messagingapp.Stores{Conduct: repo, Reminders: repo}, nil, nil, nil)
	h.deps.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	reviewed := now.AddDate(0, 0, -domain.DefaultGoalStaleDays)
	th := domain.ThreadDetail{Thread: domain.Thread{ID: 7, Goal: "Ship", GoalReviewedAt: &reviewed}}

	g := h.threadGoalState(context.Background(), th, now)

	if !g.stale || g.reminders != 0 {
		t.Fatalf("goal state = %+v, want stale without reminders", g)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "thread_id=7") {
		t.Fatalf("logs = %q, want a warning naming the thread", logs.String())
	}
}
