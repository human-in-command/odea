package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestThreadStepsRepoEncryptedRoundTripAndSwapInProgress(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	threadID, agentID := seedThreadStepsThread(t, ctx, pool)

	ring, err := domain.NewEphemeralSecretKeyRing("k1")
	if err != nil {
		t.Fatalf("key ring: %v", err)
	}
	repo := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	txMgr := postgres.NewTxManager(pool)

	firstAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	plan1, err := domain.PlanThreadStepsReplacement(threadID, nil, []domain.ThreadStepInput{
		{Body: "First secret step", Status: domain.ThreadStepStatusInProgress},
		{Body: "Second secret step", Status: domain.ThreadStepStatusToDiscuss},
	}, "0", agentID, firstAt)
	if err != nil {
		t.Fatalf("plan1: %v", err)
	}
	var saved1 []domain.ThreadStep
	if err := txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var rErr error
		saved1, rErr = repo.ReplaceThreadSteps(txCtx, threadID, plan1)
		return rErr
	}); err != nil {
		t.Fatalf("ReplaceThreadSteps plan1: %v", err)
	}
	if len(saved1) != 2 || saved1[0].ID <= 0 || saved1[1].ID <= saved1[0].ID {
		t.Fatalf("unexpected saved1: %+v", saved1)
	}

	var storedBody string
	var keyID *string
	if err := pool.QueryRow(ctx, `SELECT body, content_key_id FROM thread_steps WHERE id = $1`, saved1[0].ID).Scan(&storedBody, &keyID); err != nil {
		t.Fatalf("inspect raw thread_steps row: %v", err)
	}
	if keyID == nil || *keyID != "k1" || strings.Contains(storedBody, "First secret step") {
		t.Fatalf("expected encrypted body with key k1, got key=%v body=%q", keyID, storedBody)
	}

	listed, err := repo.ListThreadSteps(ctx, threadID)
	if err != nil {
		t.Fatalf("ListThreadSteps: %v", err)
	}
	if len(listed) != 2 || listed[0].Body != "First secret step" || listed[1].Body != "Second secret step" {
		t.Fatalf("decrypted list mismatch: %+v", listed)
	}

	secondAt := firstAt.Add(time.Hour)
	id1, id2 := listed[0].ID, listed[1].ID
	plan2, err := domain.PlanThreadStepsReplacement(threadID, listed, []domain.ThreadStepInput{
		{ID: &id1, Body: "First secret step", Status: domain.ThreadStepStatusDone},
		{ID: &id2, Body: "Second secret step", Status: domain.ThreadStepStatusInProgress},
	}, domain.ThreadStepsVersion(listed), agentID, secondAt)
	if err != nil {
		t.Fatalf("plan2: %v", err)
	}
	if err := txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		_, rErr := repo.ReplaceThreadSteps(txCtx, threadID, plan2)
		return rErr
	}); err != nil {
		t.Fatalf("ReplaceThreadSteps swap in_progress: %v", err)
	}

	listed2, err := repo.ListThreadSteps(ctx, threadID)
	if err != nil {
		t.Fatalf("ListThreadSteps after swap: %v", err)
	}
	if len(listed2) != 2 || listed2[0].Status != domain.ThreadStepStatusDone || listed2[1].Status != domain.ThreadStepStatusInProgress {
		t.Fatalf("unexpected statuses after swap: %+v", listed2)
	}

	thirdAt := secondAt.Add(time.Hour)
	plan3, err := domain.PlanThreadStepsReplacement(threadID, listed2, []domain.ThreadStepInput{
		{ID: &id1, Body: "First secret step", Status: domain.ThreadStepStatusDone},
		{Body: "Middle inserted step", Status: domain.ThreadStepStatusToDiscuss},
		{ID: &id2, Body: "Second secret step", Status: domain.ThreadStepStatusInProgress},
	}, domain.ThreadStepsVersion(listed2), agentID, thirdAt)
	if err != nil {
		t.Fatalf("plan3: %v", err)
	}
	if err := txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		_, rErr := repo.ReplaceThreadSteps(txCtx, threadID, plan3)
		return rErr
	}); err != nil {
		t.Fatalf("ReplaceThreadSteps mid-insert: %v", err)
	}
	listed3, err := repo.ListThreadSteps(ctx, threadID)
	if err != nil {
		t.Fatalf("ListThreadSteps after mid-insert: %v", err)
	}
	if len(listed3) != 3 || listed3[0].Body != "First secret step" || listed3[1].Body != "Middle inserted step" || listed3[2].Body != "Second secret step" {
		t.Fatalf("unexpected order after mid-insert: %+v", listed3)
	}
}

func seedThreadStepsThread(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (threadID, agentID int64) {
	t.Helper()
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@odea.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'alice-dev', 'demo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Encrypted steps', $1, $2, 'personal') RETURNING id`, userID, agentID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	return threadID, agentID
}

func TestThreadStepsRepoTwoWritersAtOnce(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	threadID, agentID := seedThreadStepsThread(t, ctx, pool)
	repo := postgres.NewMessagingRepo(pool)
	txMgr := postgres.NewTxManager(pool)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	write := func(body string) error {
		return txMgr.WithinTx(ctx, func(txCtx context.Context) error {
			if err := repo.LockThread(txCtx, threadID); err != nil {
				return err
			}
			current, err := repo.ListThreadSteps(txCtx, threadID)
			if err != nil {
				return err
			}
			plan, err := domain.PlanThreadStepsReplacement(threadID, current, []domain.ThreadStepInput{
				{Body: body, Status: domain.ThreadStepStatusInProgress},
			}, "0", agentID, now)
			if err != nil {
				return err
			}
			_, err = repo.ReplaceThreadSteps(txCtx, threadID, plan)
			return err
		})
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, body := range []string{"Alice writes first", "Bob writes first"} {
		go func() {
			<-start
			results <- write(body)
		}()
	}
	close(start)

	saved, refused := 0, 0
	for range 2 {
		err := <-results
		var staleErr *domain.StaleThreadStepsError
		switch {
		case err == nil:
			saved++
		case errors.As(err, &staleErr):
			refused++
		default:
			t.Fatalf("unexpected write error: %v", err)
		}
	}
	steps, err := repo.ListThreadSteps(ctx, threadID)
	if err != nil {
		t.Fatalf("ListThreadSteps: %v", err)
	}
	if saved != 1 || refused != 1 || len(steps) != 1 {
		t.Fatalf("saved=%d refused=%d steps=%+v", saved, refused, steps)
	}
}
