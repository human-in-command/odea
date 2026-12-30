package messaging

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type stubGoalReminderRepo struct {
	messagingports.GovernanceConductRepository
	messagingports.ParticipantReadRepository
	reminded     int
	since        time.Time
	participants []domain.ThreadParticipant
}

func (r *stubGoalReminderRepo) CountNonSystemMessagesSince(context.Context, int64, time.Time) (int, error) {
	return domain.DefaultGoalStaleMessages, nil
}

func (r *stubGoalReminderRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return r.participants, nil
}

func (r *stubGoalReminderRepo) CountGoalRemindersSince(_ context.Context, _ int64, since time.Time) (int, error) {
	r.since = since
	return r.reminded, nil
}

func (r *stubGoalReminderRepo) ListPinnedDocFreshness(context.Context, int64) ([]domain.PinnedDocFreshness, error) {
	return nil, nil
}

func TestPostGoalStaleReminderAimsAtThePilot(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	reviewed := now.AddDate(0, 0, -domain.DefaultGoalStaleDays)
	pilot, other := int64(1), int64(2)
	repo := &stubGoalReminderRepo{
		reminded:     domain.GoalFirmReminderFrom - 1,
		participants: []domain.ThreadParticipant{{AgentID: pilot}, {AgentID: other}},
	}
	svc := NewService(stubInlineTx{}, Stores{
		Conduct:          repo,
		ParticipantReads: repo,
		Reminders:        repo,
	}, nil, nil, stubFixedClock{now: now})
	th := domain.Thread{ID: 7, Goal: "Ship", GoalReviewedAt: &reviewed, CreatedBy: pilot}

	if rem := svc.postGoalStaleReminder(context.Background(), th, domain.ConductAuthor{AgentID: &other}, now); rem != nil {
		t.Fatalf("non-pilot reminded: %+v", rem)
	}
	rem := svc.postGoalStaleReminder(context.Background(), th, domain.ConductAuthor{AgentID: &pilot}, now)
	if rem == nil || !rem.Firm || !strings.HasPrefix(rem.Line, "reminder 3: ") {
		t.Fatalf("pilot reminder = %+v, want the firm third one", rem)
	}
	if !repo.since.Equal(reviewed) {
		t.Fatalf("counted since %v, want the last review %v", repo.since, reviewed)
	}
}
