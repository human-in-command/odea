package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubStepsReminderRepo struct {
	ports.ConductRepository
	last     *time.Time
	ended    bool
	err      error
	recorded []domain.ConductEventRecord
}

func (r *stubStepsReminderRepo) LastThreadStepsUpdate(context.Context, int64) (*time.Time, error) {
	return r.last, r.err
}

func (r *stubStepsReminderRepo) HasDelegatedSessionEndedSince(context.Context, int64, time.Time) (bool, error) {
	return r.ended, nil
}

func (r *stubStepsReminderRepo) HasStepsReminderSince(_ context.Context, threadID, sessionID int64, since time.Time) (bool, error) {
	for _, ev := range r.recorded {
		if *ev.ThreadID == threadID && *ev.SessionID == sessionID && !ev.At.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (r *stubStepsReminderRepo) RecordConductEvent(_ context.Context, ev domain.ConductEventRecord) error {
	r.recorded = append(r.recorded, ev)
	return nil
}

func TestStepsReminderOncePerPeriodAndSessionAfterTheOthers(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	old := now.Add(-domain.ThreadStepsStaleAfter)
	repo := &stubStepsReminderRepo{last: &old}
	svc := NewService(stubInlineTx{}, Stores{StepsReminders: repo}, nil, nil, stubFixedClock{now: now})
	svc.SetConductRepository(repo)
	session := domain.Actor{Kind: domain.ActorSession, AgentID: 1, SessionID: 2}
	thread := domain.Thread{ID: 7}
	other := []domain.ConductReminder{{Rule: domain.ConductRuleTooLong, Line: "long"}}

	got := svc.withStepsReminder(context.Background(), session, thread, other, now)
	if len(got) != 2 || got[0] != other[0] || got[1].Rule != domain.ConductRuleStepsStale {
		t.Fatalf("first write = %+v", got)
	}
	if got := svc.withStepsReminder(context.Background(), session, thread, nil, now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("same period, same session = %+v", got)
	}
	session.SessionID = 3
	if got := svc.withStepsReminder(context.Background(), session, thread, nil, now); len(got) != 1 {
		t.Fatalf("another session = %+v", got)
	}
	updated := now.Add(2 * time.Hour)
	repo.last, repo.ended = &updated, true
	got = svc.withStepsReminder(context.Background(), session, thread, nil, now.Add(3*time.Hour))
	if len(got) != 1 || !strings.Contains(got[0].Line, "has ended") {
		t.Fatalf("delegated session ended after an update = %+v", got)
	}
}

func TestStepsReminderStaysSilent(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	fresh, old := now.Add(-time.Hour), now.Add(-48*time.Hour)
	session := domain.Actor{Kind: domain.ActorSession, AgentID: 1, SessionID: 2}
	for name, c := range map[string]struct {
		actor domain.Actor
		repo  stubStepsReminderRepo
	}{
		"no steps":     {actor: session, repo: stubStepsReminderRepo{ended: true}},
		"fresh":        {actor: session, repo: stubStepsReminderRepo{last: &fresh}},
		"human writer": {actor: domain.Actor{Kind: domain.ActorOperator}, repo: stubStepsReminderRepo{last: &old}},
		"read failed":  {actor: session, repo: stubStepsReminderRepo{last: &old, err: errors.New("boom")}},
	} {
		repo := c.repo
		svc := NewService(stubInlineTx{}, Stores{StepsReminders: &repo}, nil, nil, stubFixedClock{now: now})
		svc.SetConductRepository(&repo)
		if got := svc.withStepsReminder(context.Background(), c.actor, domain.Thread{ID: 7}, nil, now); len(got) != 0 || len(repo.recorded) != 0 {
			t.Errorf("%s: %+v, recorded %d", name, got, len(repo.recorded))
		}
	}
}
