package messaging

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type stubPinnedDocRepo struct {
	messagingports.GovernanceConductRepository
	messagingports.ParticipantReadRepository
	docs         []domain.PinnedDocFreshness
	messages     int
	participants []domain.ThreadParticipant
}

func (stub *stubPinnedDocRepo) ListPinnedDocFreshness(context.Context, int64, int64, int64) ([]domain.PinnedDocFreshness, error) {
	return stub.docs, nil
}

func (stub *stubPinnedDocRepo) CountNonSystemMessagesSince(context.Context, int64, time.Time) (int, error) {
	return stub.messages, nil
}

func (stub *stubPinnedDocRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return stub.participants, nil
}

func (stub *stubPinnedDocRepo) CountGoalRemindersSince(context.Context, int64, time.Time) (int, error) {
	return 0, nil
}

func (stub *stubPinnedDocRepo) AnsweredAuthorType(context.Context, int64, *int64) (string, error) {
	return "", nil
}

func TestPostPinnedDocReminderAimsAtThePilot(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -domain.DefaultPinnedDocStaleDays)
	fresh := now.Add(-time.Hour)
	pilot, other := int64(1), int64(2)
	repo := &stubPinnedDocRepo{
		docs: []domain.PinnedDocFreshness{
			{DeckID: 12, Title: "Roadmap", PinnedAt: old},
			{DeckID: 13, Title: "Fresh", PinnedAt: old, ConfirmedAt: &fresh},
		},
		messages:     domain.DefaultPinnedDocStaleMessages,
		participants: []domain.ThreadParticipant{{AgentID: pilot}, {AgentID: other}},
	}
	svc := NewService(stubInlineTx{}, Stores{
		Conduct:          repo,
		Reminders:        repo,
		ParticipantReads: repo,
	}, nil, nil, stubFixedClock{now: now})
	thread := domain.Thread{ID: 7, CreatedBy: pilot}
	asPilot := domain.ConductAuthor{AgentID: &pilot}

	if rem := svc.postPinnedDocReminder(context.Background(), thread, domain.ConductAuthor{AgentID: &other}, now); rem != nil {
		t.Fatalf("non-pilot reminded: %+v", rem)
	}
	rem := svc.postPinnedDocReminder(context.Background(), thread, asPilot, now)
	want := domain.PinnedDocStaleReminder(7, repo.docs[:1])
	if rem == nil || rem.Line != want.Line {
		t.Fatalf("pilot reminder = %+v, want only the stale document: %s", rem, want.Line)
	}
	repo.messages--
	if rem := svc.postPinnedDocReminder(context.Background(), thread, asPilot, now); rem != nil {
		t.Fatalf("quiet thread reminded: %+v", rem)
	}
}
