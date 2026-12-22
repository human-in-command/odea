package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestCountGoalRemindersSinceReview(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	reviewed := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	thread, otherThread := int64(501), int64(502)
	events := postgres.NewConductRepo(pool)
	for _, ev := range []domain.ConductEventRecord{
		{At: reviewed.Add(-time.Hour), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeReminded, ThreadID: &thread},
		{At: reviewed.Add(time.Hour), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeReminded, ThreadID: &thread},
		{At: reviewed.Add(2 * time.Hour), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeReminded, ThreadID: &thread},
		{At: reviewed.Add(time.Hour), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeFollowed, ThreadID: &thread},
		{At: reviewed.Add(time.Hour), Rule: domain.ConductRuleBurst, Outcome: domain.ConductOutcomeReminded, ThreadID: &thread},
		{At: reviewed.Add(time.Hour), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeReminded, ThreadID: &otherThread},
	} {
		if err := events.RecordConductEvent(ctx, ev); err != nil {
			t.Fatalf("record conduct event: %v", err)
		}
	}
	got, err := postgres.NewMessagingRepo(pool).CountGoalRemindersSince(ctx, thread, reviewed)
	if err != nil {
		t.Fatalf("CountGoalRemindersSince: %v", err)
	}
	if got != 2 {
		t.Fatalf("CountGoalRemindersSince = %d, want 2", got)
	}
}
