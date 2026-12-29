package postgres_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/adapters/s3"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/server/internal/testpg"
)

type pgBackfillFixture struct {
	userID       int64
	machineID    int64
	agentID      int64
	humanAgentID int64
	threadID     int64
	deckID       int64
	documentID   int64
	blockID      int64
	decisionID   int64
	presetID     int64
	stepID       int64
	messageIDs   []int64
	cardMsgID    int64
	attIDs       []int64
	attPayloads  map[int64][]byte
	secretID     int64
}

func pgRing(t *testing.T, activeID, activeByte, former string) domain.SecretKeyRing {
	t.Helper()
	ring, err := domain.NewSecretKeyRingFromHex(activeID, strings.Repeat(activeByte, 32))
	if err != nil {
		t.Fatalf("build ring %s: %v", activeID, err)
	}
	if former != "" {
		if err := ring.AddFormerKeys(former); err != nil {
			t.Fatalf("add former keys: %v", err)
		}
	}
	return ring
}

func seedPlainBackfillFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool, objects *s3.MemoryObjectStore, ringV1 domain.SecretKeyRing, prefix string) pgBackfillFixture {
	t.Helper()
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	fix := pgBackfillFixture{attPayloads: make(map[int64][]byte)}

	fix.userID = pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ($1, 'Backfill User', $2, 'active') RETURNING id
	`, prefix+"-user", prefix+"@example.test")
	fix.machineID = pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, $2, 'machine', $3) RETURNING id
	`, fix.userID, prefix+"-box", now)
	fix.agentID = pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, $2, 'codex', 'perso/odea', $3, $3) RETURNING id
	`, fix.machineID, prefix+"-worker", now)
	fix.humanAgentID = pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, user_id, created_at, last_seen_at)
		VALUES ($1, $2, 'human', 'odea', $3, $4, $4) RETURNING id
	`, fix.machineID, prefix+"-human", fix.userID, now)

	fix.threadID = pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, goal, created_by, scope, owner_user_id)
		VALUES ('CobaltVoyager thread subject', 'CobaltVoyager goal target', $1, 'personal', $2) RETURNING id
	`, fix.agentID, fix.userID)

	for idx := 1; idx <= 5; idx++ {
		body := fmt.Sprintf("VelvetBeacon message payload %d", idx)
		var fpArg *string
		if idx == 1 {
			fpVal, err := domain.LaunchBriefFingerprint(ringV1, fix.threadID, body)
			if err != nil {
				t.Fatalf("launch brief fingerprint: %v", err)
			}
			fpArg = &fpVal
		}
		msgID := pgSeedOne(t, ctx, pool, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, launch_brief_fingerprint)
			VALUES ($1, $2, 'message', $3, $4, $5) RETURNING id
		`, fix.threadID, fix.userID, fix.agentID, body, fpArg)
		fix.messageIDs = append(fix.messageIDs, msgID)
	}

	fix.cardMsgID = pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, answered_by)
		VALUES ($1, $2, 'request', $3, 'Should we ship QuartzHarbor?', '["Ship QuartzHarbor now","Defer rollout"]'::jsonb, '[0]'::jsonb, 'Approved QuartzHarbor rollout', $4, $5)
		RETURNING id
	`, fix.threadID, fix.userID, fix.agentID, now, fix.humanAgentID)

	seedPlainBackfillSatellites(t, ctx, pool, objects, ringV1, prefix, now, &fix)
	return fix
}

func seedPlainBackfillSatellites(t *testing.T, ctx context.Context, pool *pgxpool.Pool, objects *s3.MemoryObjectStore, ringV1 domain.SecretKeyRing, prefix string, now time.Time, fix *pgBackfillFixture) {
	t.Helper()
	fix.deckID = pgSeedOne(t, ctx, pool, `
		INSERT INTO decks (thread_id, title, owner_agent, state)
		VALUES ($1, 'SaffronDeck title', $2, 'ready') RETURNING id
	`, fix.threadID, fix.agentID)
	fix.documentID = pgSeedOne(t, ctx, pool, `
		INSERT INTO documents (thread_id, deck_id, title, content, created_by)
		VALUES ($1, $2, 'SaffronDoc title', 'SaffronDoc body content', $3) RETURNING id
	`, fix.threadID, fix.deckID, fix.agentID)
	fix.blockID = pgSeedOne(t, ctx, pool, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', 'ObsidianBlock searchable content', 1, $3, $3, $3) RETURNING id
	`, fix.deckID, fix.threadID, fix.agentID)
	fix.decisionID = pgSeedOne(t, ctx, pool, `
		INSERT INTO decisions (thread_id, kind, text, author_agent)
		VALUES ($1, 'decision', 'EmeraldLedger decision record', $2) RETURNING id
	`, fix.threadID, fix.agentID)
	fix.presetID = pgSeedOne(t, ctx, pool, `
		INSERT INTO presets (owner_user_id, title, content)
		VALUES ($1, 'Preset title', 'Preset prompt body') RETURNING id
	`, fix.userID)
	fix.stepID = pgSeedOne(t, ctx, pool, `
		INSERT INTO thread_steps (thread_id, body, added_by)
		VALUES ($1, 'Step checklist item', $2) RETURNING id
	`, fix.threadID, fix.agentID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_pins (user_id, thread_id, kind, note)
		VALUES ($1, $2, 'waiting', 'Waiting on review')
	`, fix.userID, fix.threadID); err != nil {
		t.Fatalf("seed waiting thread_pin: %v", err)
	}

	secondThreadID := pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('EmptyPinHolder', $1, 'personal', $2) RETURNING id
	`, fix.agentID, fix.userID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_pins (user_id, thread_id, kind, note)
		VALUES ($1, $2, 'pin', NULL)
	`, fix.userID, secondThreadID); err != nil {
		t.Fatalf("seed empty thread_pin: %v", err)
	}

	for idx := 1; idx <= 3; idx++ {
		payload := []byte(fmt.Sprintf("AttachmentClearBytes-%d", idx))
		sum := sha256.Sum256(payload)
		objKey := fmt.Sprintf("threads/%d/%s-att-%d.txt", fix.threadID, prefix, idx)
		if _, err := objects.Put(ctx, objKey, "text/plain", int64(len(payload)), bytes.NewReader(payload)); err != nil {
			t.Fatalf("seed object %d: %v", idx, err)
		}
		attID := pgSeedOne(t, ctx, pool, `
			INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by)
			VALUES ($1, $2, 'text/plain', $3, $4, $5, $6) RETURNING id
		`, fix.threadID, fmt.Sprintf("plain-file-%d.txt", idx), int64(len(payload)), hex.EncodeToString(sum[:]), objKey, fix.agentID)
		fix.attIDs = append(fix.attIDs, attID)
		fix.attPayloads[attID] = payload
	}

	fix.secretID = pgSeedOne(t, ctx, pool, `
		INSERT INTO secrets (message_id, thread_id, note, entrusted_by, entrusted_at, expires_at, recipient_count)
		VALUES ($1, $2, 'One-time note', $3, $4, $5, 1) RETURNING id
	`, fix.messageIDs[0], fix.threadID, fix.agentID, now, now.Add(time.Hour))
	env, err := domain.SealSecret(ringV1, domain.SecretAAD(fix.threadID), []byte("entrusted-secret-payload"))
	if err != nil {
		t.Fatalf("seal secret: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO secret_plaintexts (secret_id, ciphertext, nonce, key_id)
		VALUES ($1, $2, $3, $4)
	`, fix.secretID, env.Ciphertext, env.Nonce, env.KeyID); err != nil {
		t.Fatalf("seed secret_plaintext: %v", err)
	}
}

func readPGAttachmentPlain(t *testing.T, ctx context.Context, pool *pgxpool.Pool, objects *s3.MemoryObjectStore, ring domain.SecretKeyRing, attID int64) (string, []byte, *string, bool, string) {
	t.Helper()
	var (
		threadID    int64
		storedName  string
		contentType string
		sizeBytes   int64
		objectKey   string
		keyID       *string
	)
	if err := pool.QueryRow(ctx, `
		SELECT thread_id, name, content_type, size_bytes, object_key, content_key_id
		FROM attachments WHERE id = $1
	`, attID).Scan(&threadID, &storedName, &contentType, &sizeBytes, &objectKey, &keyID); err != nil {
		t.Fatalf("read attachment %d row: %v", attID, err)
	}
	plainName, err := domain.DecryptAttachmentName(ring, threadID, keyID, storedName)
	if err != nil {
		t.Fatalf("decrypt attachment %d name: %v", attID, err)
	}
	src, meta, err := objects.Get(ctx, objectKey)
	if err != nil {
		t.Fatalf("get attachment %d object %q: %v", attID, objectKey, err)
	}
	defer func() { _ = src.Close() }()
	reader := io.ReadCloser(src)
	if keyID != nil {
		scope := domain.AttachmentStreamScope{ThreadID: threadID, ObjectKey: objectKey}
		opened, openErr := domain.OpenEncryptedAttachmentStream(ring, *keyID, scope, sizeBytes, meta.SizeBytes, src)
		if openErr != nil {
			t.Fatalf("open encrypted attachment %d stream: %v", attID, openErr)
		}
		reader = opened
		defer func() { _ = opened.Close() }()
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read attachment %d stream: %v", attID, err)
	}
	return plainName, body, keyID, meta.Encrypted, meta.ContentType
}

func assertBackfillSearchMatches(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fix pgBackfillFixture, stage string, ring domain.SecretKeyRing) {
	t.Helper()
	searchRepo := postgres.NewMemorySearchRepo(pool, ring)
	scope := memoryports.SearchScope{ThreadIDs: []int64{fix.threadID}}
	for _, tc := range []struct {
		kind domain.MemorySearchScope
		word string
		want int64
	}{
		{domain.MemorySearchScopeThreads, "cobaltvoyager", fix.threadID},
		{domain.MemorySearchScopeMessages, "velvetbeacon", fix.messageIDs[0]},
		{domain.MemorySearchScopeDocuments, "obsidianblock", fix.blockID},
	} {
		matches, err := searchRepo.FindMatches(ctx, scope, domain.MemorySearchQuery{
			Scope: tc.kind,
			Terms: []domain.MemorySearchTerm{{Words: []string{tc.word}}},
			Limit: 10,
		})
		if err != nil {
			t.Fatalf("%s search %s/%s: %v", stage, tc.kind, tc.word, err)
		}
		found := false
		for _, item := range matches {
			if item.ID == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s search %s/%s missing id %d in %+v", stage, tc.kind, tc.word, tc.want, matches)
		}
	}

	decRepo := postgres.NewMemoryDecisionsRepo(pool, ring)
	for _, word := range []string{"emeraldledger", "quartzharbor"} {
		recs, err := decRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
			ViewerUserID:  fix.userID,
			ViewerAgentID: fix.agentID,
			ThreadID:      fix.threadID,
			Terms:         []domain.MemorySearchTerm{{Words: []string{word}}},
			Limit:         10,
		})
		if err != nil || len(recs) == 0 {
			t.Fatalf("%s decision search %q = (%+v, %v), want >=1", stage, word, recs, err)
		}
	}
}

func TestContentBackfillInterruptBetweenBatchesPG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ringV1 := pgRing(t, "v1", "a1", "")
	objects := s3.NewMemoryObjectStore()
	fix := seedPlainBackfillFixture(t, ctx, pool, objects, ringV1, "interr")

	authRepo := postgres.NewAuthRepo(pool)
	beforeCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("initial usage: %v", err)
	}
	beforeStatus := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOn, domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting, "v1", nil, beforeCounts,
	)
	if beforeStatus.State != domain.ContentEncryptionStateEncrypting || beforeStatus.PlainRows == 0 || beforeStatus.PlainAttachments != 3 {
		t.Fatalf("unexpected pre-backfill status: %+v", beforeStatus)
	}

	contentRepo := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	txMgr := postgres.NewTxManager(pool)
	stopErr := errors.New("interrupt after first messages batch")
	interrupted := contentapp.NewReencryptor(txMgr, contentRepo, ringV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2).
		WithAfterBatchHook(func(table string, _ contentapp.ReencryptReport) error {
			if table == "messages" {
				return stopErr
			}
			return nil
		})
	partial, err := interrupted.Run(ctx)
	if !errors.Is(err, stopErr) || partial.Resealed == 0 {
		t.Fatalf("interrupted run = (%+v, %v), want stopErr with partial commits", partial, err)
	}

	var encMsgCount, plainMsgCount int64
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE content_key_id = 'v1'), COUNT(*) FILTER (WHERE content_key_id IS NULL)
		FROM messages WHERE thread_id = $1
	`, fix.threadID).Scan(&encMsgCount, &plainMsgCount); err != nil {
		t.Fatalf("count partial messages: %v", err)
	}
	if encMsgCount != 2 || plainMsgCount != 4 {
		t.Fatalf("after interruption messages = (enc=%d, plain=%d), want (2, 4)", encMsgCount, plainMsgCount)
	}

	resumed := contentapp.NewReencryptor(txMgr, contentRepo, ringV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	second, err := resumed.Run(ctx)
	if err != nil || second.Unreadable != 0 {
		t.Fatalf("resumed run = (%+v, %v), want clean finish", second, err)
	}

	afterCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("post-backfill usage: %v", err)
	}
	afterStatus := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOn, domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting, "v1", nil, afterCounts,
	)
	if afterStatus.PlainRows != 0 || afterStatus.PlainAttachments != 0 || afterStatus.State != domain.ContentEncryptionStateEncrypted {
		t.Fatalf("post-backfill status = %+v, want 0 plain and encrypted", afterStatus)
	}

	msgRepo := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	for idx, msgID := range fix.messageIDs {
		gotMsg, msgErr := msgRepo.GetMessage(ctx, msgID)
		wantBody := fmt.Sprintf("VelvetBeacon message payload %d", idx+1)
		if msgErr != nil || gotMsg.Content != wantBody {
			t.Fatalf("message %d = (%q, %v), want %q", msgID, gotMsg.Content, msgErr, wantBody)
		}
	}
	for idx, attID := range fix.attIDs {
		name, body, keyID, enc, _ := readPGAttachmentPlain(t, ctx, pool, objects, ringV1, attID)
		wantName := fmt.Sprintf("plain-file-%d.txt", idx+1)
		if name != wantName || !bytes.Equal(body, fix.attPayloads[attID]) || keyID == nil || *keyID != "v1" || !enc {
			t.Fatalf("attachment %d mismatch: name=%q enc=%v keyID=%v", attID, name, enc, keyID)
		}
	}

	idempotent, err := resumed.Run(ctx)
	if err != nil || idempotent.Resealed != 0 || idempotent.Unreadable != 0 || idempotent.Current == 0 {
		t.Fatalf("idempotent re-run = (%+v, %v), want resealed=0 unreadable=0 current>0", idempotent, err)
	}
}

func TestContentKeyRotationEndToEndIncludingSearchPG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	keyV1Hex := strings.Repeat("a1", 32)
	ringV1 := pgRing(t, "v1", "a1", "")
	ringV2WithV1 := pgRing(t, "v2", "b2", "v1:"+keyV1Hex)
	ringV2Alone := pgRing(t, "v2", "b2", "")

	objects := s3.NewMemoryObjectStore()
	fix := seedPlainBackfillFixture(t, ctx, pool, objects, ringV1, "rotate")
	assertBackfillSearchMatches(t, ctx, pool, fix, "plain baseline", domain.SecretKeyRing{})

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	contentRepo := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)

	backfill := contentapp.NewReencryptor(txMgr, contentRepo, ringV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	if report, err := backfill.Run(ctx); err != nil || report.Unreadable != 0 {
		t.Fatalf("backfill to v1 = (%+v, %v)", report, err)
	}
	assertBackfillSearchMatches(t, ctx, pool, fix, "encrypted v1", ringV1)

	preRotCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("pre-rotation usage: %v", err)
	}
	preRotStatus := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOn, domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting, "v2", []string{"v1"}, preRotCounts,
	)
	if preRotStatus.CanRemoveFormerKeys || preRotStatus.FormerKeyRemoval != domain.FormerKeyRemovalKeep || len(preRotStatus.FormerKeys) != 1 || preRotStatus.FormerKeys[0].SafeToRemove {
		t.Fatalf("before rotation v1 must not be safe to remove: %+v", preRotStatus)
	}

	rotate := contentapp.NewReencryptor(txMgr, contentRepo, ringV2WithV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	if report, err := rotate.Run(ctx); err != nil || report.Unreadable != 0 || report.Resealed == 0 {
		t.Fatalf("rotate v1->v2 = (%+v, %v)", report, err)
	}

	postRotCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("post-rotation usage: %v", err)
	}
	postRotStatus := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOn, domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting, "v2", []string{"v1"}, postRotCounts,
	)
	if !postRotStatus.CanRemoveFormerKeys || postRotStatus.FormerKeyRemoval != domain.FormerKeyRemovalSafe || postRotStatus.OldKeyRows != 0 || postRotStatus.OldKeyAttachments != 0 {
		t.Fatalf("after rotation v1 must be safe to remove: %+v", postRotStatus)
	}

	assertBackfillSearchMatches(t, ctx, pool, fix, "v2 alone after removing v1", ringV2Alone)
	verifyRotatedPayloadsUnderV2Alone(t, ctx, pool, objects, fix, ringV2Alone)
}

func verifyRotatedPayloadsUnderV2Alone(t *testing.T, ctx context.Context, pool *pgxpool.Pool, objects *s3.MemoryObjectStore, fix pgBackfillFixture, ringV2Alone domain.SecretKeyRing) {
	t.Helper()
	var storedFP string
	if err := pool.QueryRow(ctx, `SELECT launch_brief_fingerprint FROM messages WHERE id = $1`, fix.messageIDs[0]).Scan(&storedFP); err != nil {
		t.Fatalf("read fingerprint: %v", err)
	}
	wantFP, err := domain.LaunchBriefFingerprint(ringV2Alone, fix.threadID, "VelvetBeacon message payload 1")
	if err != nil || storedFP != wantFP {
		t.Fatalf("launch_brief_fingerprint = %q, want %q (err=%v)", storedFP, wantFP, err)
	}

	var secEnv domain.SecretEnvelope
	if err := pool.QueryRow(ctx, `SELECT ciphertext, nonce, key_id FROM secret_plaintexts WHERE secret_id = $1`, fix.secretID).
		Scan(&secEnv.Ciphertext, &secEnv.Nonce, &secEnv.KeyID); err != nil {
		t.Fatalf("read rotated secret: %v", err)
	}
	plainSecret, err := domain.OpenSecret(ringV2Alone, domain.SecretAAD(fix.threadID), secEnv)
	if err != nil || string(plainSecret) != "entrusted-secret-payload" || secEnv.KeyID != "v2" {
		t.Fatalf("rotated secret = (%q, key=%q, err=%v)", plainSecret, secEnv.KeyID, err)
	}

	for idx, attID := range fix.attIDs {
		name, body, keyID, enc, _ := readPGAttachmentPlain(t, ctx, pool, objects, ringV2Alone, attID)
		if name != fmt.Sprintf("plain-file-%d.txt", idx+1) || !bytes.Equal(body, fix.attPayloads[attID]) || keyID == nil || *keyID != "v2" || !enc {
			t.Fatalf("rotated attachment %d mismatch: name=%q key=%v enc=%v", attID, name, keyID, enc)
		}
	}

	var rawSubject, rawMessage string
	if err := pool.QueryRow(ctx, `SELECT subject FROM threads WHERE id = $1`, fix.threadID).Scan(&rawSubject); err != nil {
		t.Fatalf("raw thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT content FROM messages WHERE id = $1`, fix.messageIDs[0]).Scan(&rawMessage); err != nil {
		t.Fatalf("raw message: %v", err)
	}
	if strings.Contains(rawSubject, "CobaltVoyager") || strings.Contains(rawMessage, "VelvetBeacon") {
		t.Fatalf("raw ciphertext leaked plaintext: subj=%q msg=%q", rawSubject, rawMessage)
	}
}
