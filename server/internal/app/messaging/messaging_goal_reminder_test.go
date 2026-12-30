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
		GoalReminders:    repo,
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

type stubReplyParent struct {
	messagingports.MessageReadRepository
	author int64
}

func (r stubReplyParent) GetMessage(context.Context, int64) (domain.Message, error) {
	return domain.Message{AuthorAgent: &r.author}, nil
}

func TestCheckPostGoalReview(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	reviewed := now.AddDate(0, 0, -domain.DefaultGoalStaleDays)
	pilot, other, human := int64(1), int64(2), int64(3)
	session := domain.Actor{Kind: domain.ActorSession}
	parent := int64(40)
	limit := domain.DefaultGoalReviewRefuseAt
	for _, tc := range []struct {
		name            string
		actor           domain.Actor
		writer          int64
		reminded        int
		refuseAt        int
		replyTo         *int64
		replyToAuthorID int64
		refused         bool
	}{
		{"pilot at the threshold", session, pilot, limit, limit, nil, 0, true},
		{"pilot below the threshold", session, pilot, limit - 1, limit, nil, 0, false},
		{"refusal turned off", session, pilot, 99, 0, nil, 0, false},
		{"another agent", session, other, limit, limit, nil, 0, false},
		{"a human", domain.Actor{Kind: domain.ActorOperator}, pilot, limit, limit, nil, 0, false},
		{"answer to a human", session, pilot, limit, limit, &parent, human, false},
		{"answer to an agent", session, pilot, limit, limit, &parent, other, true},
	} {
		repo := &stubGoalReminderRepo{
			reminded: tc.reminded,
			participants: []domain.ThreadParticipant{
				{AgentID: pilot}, {AgentID: other}, {AgentID: human, AgentType: "human"},
			},
		}
		svc := NewService(stubInlineTx{}, Stores{
			Conduct:          repo,
			ParticipantReads: repo,
			GoalReminders:    repo,
			MessageReads:     stubReplyParent{author: tc.replyToAuthorID},
		}, nil, nil, stubFixedClock{now: now})
		svc.SetConductConfig(domain.ConductConfig{GoalReviewRefuseAt: tc.refuseAt})
		thread := domain.Thread{ID: 7, Goal: "Ship", GoalReviewedAt: &reviewed, CreatedBy: pilot}

		err := svc.checkPostGoalReview(context.Background(), tc.actor, thread, resolvedActorIdentity{agentID: tc.writer}, domain.MessageKindMessage, tc.replyTo, false, now)
		if (err != nil) != tc.refused {
			t.Errorf("%s: err = %v, want refused %v", tc.name, err, tc.refused)
		}
	}
}
