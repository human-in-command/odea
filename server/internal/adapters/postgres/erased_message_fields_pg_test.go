package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func TestErasedMessageFieldsClearedAndFiltered(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	seed := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	userID := seed(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('erasereader', 'Erase Reader', 'erasereader@example.test', TRUE, $1) RETURNING id`, now)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)

	ring := mustRing(t, "v1", 0x11, nil)
	sealText := func(column, plain string) (string, *string) {
		t.Helper()
		sealed, keyID, err := domain.WriteStoredContent(
			domain.ContentEncryptionOn,
			ring,
			domain.ThreadContentScope("messages", column, threadID),
			plain,
		)
		if err != nil {
			t.Fatalf("seal %s: %v", column, err)
		}
		return sealed, keyID
	}
	sealJSON := func(column, rawJSON string) []byte {
		t.Helper()
		sealed, _, err := domain.WriteStoredContentJSON(
			domain.ContentEncryptionOn,
			ring,
			domain.ThreadContentScope("messages", column, threadID),
			[]byte(rawJSON),
		)
		if err != nil {
			t.Fatalf("seal %s: %v", column, err)
		}
		return sealed
	}

	sealedContent, sealedKeyID := sealText("content", "question?")
	sealedSummary, _ := sealText("summary", "sum")
	sealedEvidence := sealJSON("evidence", `[{"command":"ls"}]`)
	sealedOptions := sealJSON("options", `["a","b"]`)
	sealedAnswerText, _ := sealText("answer_text", "a")
	sealedWithdrawnReason, _ := sealText("withdrawn_reason", "later")

	cardID := seed(`
		INSERT INTO messages (
			thread_id, owner_user_id, kind, author_agent, content, summary,
			evidence, secret_like, options, recommended, answer_options, answer_text,
			withdrawn_reason, confidences, stakes, search_marks, content_key_id, created_at
		) VALUES (
			$1, $2, 'request', $3, $4, $5,
			$6::jsonb, '["tok"]'::jsonb, $7::jsonb, 0, '[0]'::jsonb, $8,
			$9, '[90, 10]'::jsonb, 'none', '{1, 2}'::bigint[], $10, $11
		) RETURNING id
	`, threadID, userID, agentID, sealedContent, sealedSummary,
		sealedEvidence, sealedOptions, sealedAnswerText,
		sealedWithdrawnReason, sealedKeyID, now)

	legacyDeletedID := seed(`
		INSERT INTO messages (
			thread_id, owner_user_id, kind, author_agent, content,
			evidence, secret_like, options, recommended,
			confidences, stakes, deleted_at, deleted_by, deleted_reason, created_at
		) VALUES (
			$1, $2, 'request', $3, '',
			'[{"command":"pwd"}]'::jsonb, '["key"]'::jsonb, '["x","y"]'::jsonb, 1,
			'[80, 20]'::jsonb, 'other', $4, 'person', 'cleanup', $4
		) RETURNING id
	`, threadID, userID, agentID, now)

	msgs := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	ui := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)

	got, err := msgs.GetRequestDetailRow(ctx, cardID)
	if err != nil {
		t.Fatalf("GetRequestDetailRow before erase: %v", err)
	}
	if got.Content != "question?" {
		t.Fatalf("GetRequestDetailRow content = %q, want %q", got.Content, "question?")
	}
	if _, err := msgs.GetRequestDetailRow(ctx, legacyDeletedID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetRequestDetailRow legacy deleted = %v, want ErrNotFound", err)
	}

	if _, err := ui.EraseMessageTx(ctx, uiports.EraseMessageParams{
		ThreadID:  threadID,
		MessageID: cardID,
		Signer:    "person",
		Reason:    "cleanup",
		Now:       now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("EraseMessageTx: %v", err)
	}

	var (
		content, summary, answerText, withdrawnReason, stakes, contentKeyID *string
		evidence, secretLike, options, answerOptions, confidences           []byte
		recommended                                                         *int
		searchMarks                                                         []int64
	)
	if err := pool.QueryRow(ctx, `
		SELECT content, summary, evidence, secret_like, options, recommended,
		       answer_options, answer_text, withdrawn_reason, confidences, stakes,
		       search_marks, content_key_id
		FROM messages WHERE id = $1
	`, cardID).Scan(
		&content, &summary, &evidence, &secretLike, &options, &recommended,
		&answerOptions, &answerText, &withdrawnReason, &confidences, &stakes,
		&searchMarks, &contentKeyID,
	); err != nil {
		t.Fatalf("inspect erased row: %v", err)
	}
	if content == nil || *content != "" {
		t.Errorf("content = %v, want empty string", content)
	}
	if summary != nil || evidence != nil || secretLike != nil || options != nil || recommended != nil ||
		answerOptions != nil || answerText != nil || withdrawnReason != nil || confidences != nil ||
		stakes != nil || searchMarks != nil || contentKeyID != nil {
		t.Errorf("erased row still has non-null fields: summary=%v evidence=%s secret_like=%s options=%s recommended=%v answer_options=%s answer_text=%v withdrawn_reason=%v confidences=%s stakes=%v search_marks=%v content_key_id=%v",
			summary, evidence, secretLike, options, recommended, answerOptions, answerText, withdrawnReason, confidences, stakes, searchMarks, contentKeyID)
	}

	if _, err := msgs.GetRequestDetailRow(ctx, cardID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetRequestDetailRow after erase = %v, want ErrNotFound", err)
	}

	extras, err := msgs.ListMessageExtrasRaw(ctx, []int64{cardID, legacyDeletedID})
	if err != nil {
		t.Fatalf("ListMessageExtrasRaw: %v", err)
	}
	if len(extras) != 2 {
		t.Fatalf("len(extras) = %d, want 2", len(extras))
	}
	for _, ex := range extras {
		if ex.DeletedAt == nil {
			t.Errorf("msg %d: DeletedAt is nil", ex.ID)
		}
		if len(ex.EvRaw) != 0 || len(ex.SecRaw) != 0 || len(ex.OptRaw) != 0 || ex.Recommended != nil || len(ex.ConfidencesRaw) != 0 || ex.Stakes != "" {
			t.Errorf("msg %d: ListMessageExtrasRaw kept deleted fields: %+v", ex.ID, ex)
		}
	}
}
