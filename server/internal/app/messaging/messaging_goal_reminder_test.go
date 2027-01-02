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

	lastAuthorType    string
	repliedAuthorType string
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

func (r *stubGoalReminderRepo) ListPinnedDocFreshness(context.Context, int64, int64, int64) ([]domain.PinnedDocFreshness, error) {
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

func (r *stubGoalReminderRepo) AnsweredAuthorType(_ context.Context, _ int64, messageID *int64) (string, error) {
	if messageID == nil {
		return r.lastAuthorType, nil
	}
	return r.repliedAuthorType, nil
}

func TestCheckPostGoalReview(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	reviewed := now.AddDate(0, 0, -domain.DefaultGoalStaleDays)
	pilot, other := int64(1), int64(2)
	session := domain.Actor{Kind: domain.ActorSession}
	parent := int64(40)
	limit := domain.DefaultGoalReviewRefuseAt
	message, request := domain.MessageKindMessage, domain.MessageKindRequest
	for _, tc := range []struct {
		name          string
		actor         domain.Actor
		writer        int64
		reminded      int
		refuseAt      int
		kind          string
		replyTo       *int64
		defaulted     bool
		repliedAuthor string
		lastAuthor    string
		refused       bool
	}{
		{"pilot at the threshold", session, pilot, limit, limit, message, nil, false, "", "claude-code", true},
		{"pilot below the threshold", session, pilot, limit - 1, limit, message, nil, false, "", "claude-code", false},
		{"refusal turned off", session, pilot, 99, 0, message, nil, false, "", "claude-code", false},
		{"another agent", session, other, limit, limit, message, nil, false, "", "claude-code", false},
		{"a human", domain.Actor{Kind: domain.ActorOperator}, pilot, limit, limit, message, nil, false, "", "claude-code", false},
		{"chosen reply to a human", session, pilot, limit, limit, message, &parent, false, "human", "claude-code", false},
		{"chosen reply to an agent", session, pilot, limit, limit, message, &parent, false, "claude-code", "human", true},
		{"right after a human", session, pilot, limit, limit, message, &parent, true, "", "human", false},
		{"second message after a human", session, pilot, limit, limit, message, &parent, true, "human", "claude-code", true},
		{"request replying to a human", session, pilot, limit, limit, request, &parent, false, "human", "human", true},
	} {
		repo := &stubGoalReminderRepo{
			reminded:          tc.reminded,
			participants:      []domain.ThreadParticipant{{AgentID: pilot}, {AgentID: other}},
			repliedAuthorType: tc.repliedAuthor,
			lastAuthorType:    tc.lastAuthor,
		}
		svc := NewService(stubInlineTx{}, Stores{
			Conduct:          repo,
			ParticipantReads: repo,
			Reminders:        repo,
		}, nil, nil, stubFixedClock{now: now})
		svc.SetConductConfig(domain.ConductConfig{GoalReviewRefuseAt: tc.refuseAt})
		thread := domain.Thread{ID: 7, Goal: "Ship", GoalReviewedAt: &reviewed, CreatedBy: pilot}

		err := svc.checkPostGoalReview(context.Background(), tc.actor, thread, resolvedActorIdentity{agentID: tc.writer}, tc.kind, tc.replyTo, tc.defaulted, now)
		if (err != nil) != tc.refused {
			t.Errorf("%s: err = %v, want refused %v", tc.name, err, tc.refused)
		}
	}
}
