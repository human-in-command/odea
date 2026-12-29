package postgres_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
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

func TestContentReturnToPlainBeforeDowngradePG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ringV1 := pgRing(t, "v1", "c3", "")
	objects := s3.NewMemoryObjectStore()
	fix := seedPlainBackfillFixture(t, ctx, pool, objects, ringV1, "downgrade")

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	contentRepo := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)

	encryptPass := contentapp.NewReencryptor(txMgr, contentRepo, ringV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	if report, err := encryptPass.Run(ctx); err != nil || report.Unreadable != 0 {
		t.Fatalf("encrypt pass = (%+v, %v)", report, err)
	}

	beforeCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("pre-downgrade usage: %v", err)
	}
	beforeOff := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOff, domain.ContentReencryptTargetPlain,
		domain.ContentKeyLasting, "v1", nil, beforeCounts,
	)
	if beforeOff.ReadyForDowngrade || beforeOff.EncryptedContentRows == 0 || beforeOff.EncryptedContentAttachments != 3 {
		t.Fatalf("before decrypt status must not be ready for downgrade: %+v", beforeOff)
	}

	plainPass := contentapp.NewReencryptor(txMgr, contentRepo, ringV1).
		WithContentStore(contentRepo).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetPlain).
		WithBatchSize(2)
	plainReport, err := plainPass.Run(ctx)
	if err != nil || plainReport.Unreadable != 0 || plainReport.Decrypted == 0 {
		t.Fatalf("return-to-plain pass = (%+v, %v)", plainReport, err)
	}

	afterCounts, err := authRepo.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("post-downgrade usage: %v", err)
	}
	afterOff := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOff, domain.ContentReencryptTargetPlain,
		domain.ContentKeyLasting, "v1", nil, afterCounts,
	)
	if !afterOff.ReadyForDowngrade || afterOff.State != domain.ContentEncryptionStatePlain || afterOff.EncryptedContentRows != 0 || afterOff.EncryptedContentAttachments != 0 {
		t.Fatalf("after decrypt status must be ready for downgrade: %+v", afterOff)
	}

	var keyID *string
	var marks []int64
	if err := pool.QueryRow(ctx, `SELECT content_key_id, search_marks FROM threads WHERE id = $1`, fix.threadID).Scan(&keyID, &marks); err != nil {
		t.Fatalf("inspect decrypted thread: %v", err)
	}
	if keyID != nil || marks != nil {
		t.Fatalf("decrypted thread still carries keyID=%v marks=%v", keyID, marks)
	}
	for idx, attID := range fix.attIDs {
		name, body, attKey, enc, contentType := readPGAttachmentPlain(t, ctx, pool, objects, domain.SecretKeyRing{}, attID)
		if name != fmt.Sprintf("plain-file-%d.txt", idx+1) || !bytes.Equal(body, fix.attPayloads[attID]) || attKey != nil || enc || contentType != "text/plain" {
			t.Fatalf("decrypted attachment %d mismatch: name=%q key=%v enc=%v ct=%q", attID, name, attKey, enc, contentType)
		}
	}

	searchRepo := postgres.NewMemorySearchRepo(pool, domain.SecretKeyRing{})
	matches, err := searchRepo.FindMatches(ctx, memoryports.SearchScope{ThreadIDs: []int64{fix.threadID}}, domain.MemorySearchQuery{
		Scope: domain.MemorySearchScopeMessages,
		Terms: []domain.MemorySearchTerm{{Words: []string{"velvetbeacon"}}},
		Limit: 10,
	})
	if err != nil || len(matches) == 0 {
		t.Fatalf("plaintext search after return to plain = (%+v, %v)", matches, err)
	}
}

type encryptedBackupSnapshot struct {
	threadSubj   string
	threadKey    *string
	threadMarks  []int64
	msgContent   string
	msgKey       *string
	msgMarks     []int64
	attName      string
	attSize      int64
	attSHA       string
	attObjKey    string
	attKey       *string
	rawCipherObj []byte
	rawObjSize   int64
}

func captureEncryptedBackup(t *testing.T, ctx context.Context, srcPool *pgxpool.Pool, srcObjects *s3.MemoryObjectStore, fix pgBackfillFixture) encryptedBackupSnapshot {
	t.Helper()
	var snap encryptedBackupSnapshot
	if err := srcPool.QueryRow(ctx, `SELECT subject, content_key_id, search_marks FROM threads WHERE id = $1`, fix.threadID).
		Scan(&snap.threadSubj, &snap.threadKey, &snap.threadMarks); err != nil {
		t.Fatalf("snapshot thread: %v", err)
	}
	if err := srcPool.QueryRow(ctx, `SELECT content, content_key_id, search_marks FROM messages WHERE id = $1`, fix.messageIDs[0]).
		Scan(&snap.msgContent, &snap.msgKey, &snap.msgMarks); err != nil {
		t.Fatalf("snapshot message: %v", err)
	}
	if err := srcPool.QueryRow(ctx, `SELECT name, size_bytes, sha256, object_key, content_key_id FROM attachments WHERE id = $1`, fix.attIDs[0]).
		Scan(&snap.attName, &snap.attSize, &snap.attSHA, &snap.attObjKey, &snap.attKey); err != nil {
		t.Fatalf("snapshot attachment: %v", err)
	}
	rawObjReader, rawObjMeta, err := srcObjects.Get(ctx, snap.attObjKey)
	if err != nil {
		t.Fatalf("snapshot object: %v", err)
	}
	snap.rawCipherObj, err = io.ReadAll(rawObjReader)
	_ = rawObjReader.Close()
	if err != nil {
		t.Fatalf("read snapshot object: %v", err)
	}
	snap.rawObjSize = rawObjMeta.SizeBytes
	return snap
}

func restoreEncryptedBackup(t *testing.T, ctx context.Context, restorePool *pgxpool.Pool, restoredObjects *s3.MemoryObjectStore, fix pgBackfillFixture, snap encryptedBackupSnapshot) (int64, int64, int64) {
	t.Helper()
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	if _, err := restoredObjects.PutEncrypted(ctx, snap.attObjKey, snap.rawObjSize, bytes.NewReader(snap.rawCipherObj)); err != nil {
		t.Fatalf("restore object: %v", err)
	}
	rUserID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO users (id, login, display_name, email, state)
		OVERRIDING SYSTEM VALUE
		VALUES ($1, 'restored-u', 'Restored User', 'restored@example.test', 'active') RETURNING id
	`, fix.userID)
	rMachID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'restored-box', 'machine', $2) RETURNING id
	`, rUserID, now)
	rAgentID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'restored-worker', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, rMachID, now)
	rThreadID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO threads (id, subject, created_by, scope, owner_user_id, content_key_id, search_marks)
		OVERRIDING SYSTEM VALUE
		VALUES ($1, $2, $3, 'personal', $4, $5, $6) RETURNING id
	`, fix.threadID, snap.threadSubj, rAgentID, rUserID, snap.threadKey, snap.threadMarks)
	rMsgID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, content_key_id, search_marks)
		VALUES ($1, $2, 'message', $3, $4, $5, $6) RETURNING id
	`, rThreadID, rUserID, rAgentID, snap.msgContent, snap.msgKey, snap.msgMarks)
	rAttID := pgSeedOne(t, ctx, restorePool, `
		INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, content_key_id, created_by)
		VALUES ($1, $2, 'text/plain', $3, $4, $5, $6, $7) RETURNING id
	`, rThreadID, snap.attName, snap.attSize, snap.attSHA, snap.attObjKey, snap.attKey, rAgentID)
	return rThreadID, rMsgID, rAttID
}

func TestEncryptedBackupRestoreWithAndWithoutKeyPG(t *testing.T) {
	srcPool := testpg.NewDatabase(t)
	restorePool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	keyV1Hex := strings.Repeat("d4", 32)
	ringV1 := pgRing(t, "v1", "d4", "")
	ringWrong := pgRing(t, "v9", "9f", "")
	ringNewerWithFormerV1 := pgRing(t, "v2", "e5", "v1:"+keyV1Hex)

	srcObjects := s3.NewMemoryObjectStore()
	fix := seedPlainBackfillFixture(t, ctx, srcPool, srcObjects, ringV1, "backup")

	srcContent := postgres.NewContentRepo(srcPool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	if report, err := contentapp.NewReencryptor(postgres.NewTxManager(srcPool), srcContent, ringV1).
		WithContentStore(srcContent).
		WithObjectStore(srcObjects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		Run(ctx); err != nil || report.Unreadable != 0 {
		t.Fatalf("encrypt source DB = (%+v, %v)", report, err)
	}

	snap := captureEncryptedBackup(t, ctx, srcPool, srcObjects, fix)
	restoredObjects := s3.NewMemoryObjectStore()
	rThreadID, rMsgID, rAttID := restoreEncryptedBackup(t, ctx, restorePool, restoredObjects, fix, snap)

	wrongMsgRepo := postgres.NewMessagingRepo(restorePool).WithContentEncryption(domain.ContentEncryptionOn, ringWrong)
	if _, err := wrongMsgRepo.GetMessage(ctx, rMsgID); err == nil {
		t.Fatal("backup restored without matching key must not open encrypted message")
	}
	if _, err := domain.DecryptAttachmentName(ringWrong, rThreadID, snap.attKey, snap.attName); err == nil {
		t.Fatal("backup restored without matching key must not open encrypted attachment name")
	}
	wrongStream, wrongMeta, err := restoredObjects.Get(ctx, snap.attObjKey)
	if err != nil {
		t.Fatalf("get restored object: %v", err)
	}
	scope := domain.AttachmentStreamScope{ThreadID: rThreadID, ObjectKey: snap.attObjKey}
	if opened, openErr := domain.OpenEncryptedAttachmentStream(ringWrong, *snap.attKey, scope, snap.attSize, wrongMeta.SizeBytes, wrongStream); openErr == nil {
		_, readErr := io.ReadAll(opened)
		_ = opened.Close()
		if readErr == nil {
			t.Fatal("backup restored without matching key must not decrypt attachment stream")
		}
	} else {
		_ = wrongStream.Close()
	}

	restoreAuth := postgres.NewAuthRepo(restorePool)
	usage, err := restoreAuth.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatalf("restored usage: %v", err)
	}
	missingKeyStatus := domain.EvaluateContentEncryptionStatus(
		domain.ContentEncryptionOn, domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting, "v9", nil, usage,
	)
	if missingKeyStatus.State != domain.ContentEncryptionStateUnknownKey || missingKeyStatus.UnknownKeyItems == 0 || !slices.Equal(missingKeyStatus.UnknownKeyIDs, []string{"v1"}) {
		t.Fatalf("without key status = %+v, want unknown_key [v1]", missingKeyStatus)
	}

	for name, ring := range map[string]domain.SecretKeyRing{
		"original key v1":             ringV1,
		"newer active v2 + former v1": ringNewerWithFormerV1,
	} {
		goodMsgRepo := postgres.NewMessagingRepo(restorePool).WithContentEncryption(domain.ContentEncryptionOn, ring)
		gotThread, err := goodMsgRepo.GetThread(ctx, rThreadID)
		if err != nil || gotThread.Subject != "CobaltVoyager thread subject" {
			t.Fatalf("%s GetThread = (%+v, %v)", name, gotThread, err)
		}
		gotMsg, err := goodMsgRepo.GetMessage(ctx, rMsgID)
		if err != nil || gotMsg.Content != "VelvetBeacon message payload 1" {
			t.Fatalf("%s GetMessage = (%+v, %v)", name, gotMsg, err)
		}
		attName, attBody, _, _, _ := readPGAttachmentPlain(t, ctx, restorePool, restoredObjects, ring, rAttID)
		if attName != "plain-file-1.txt" || !bytes.Equal(attBody, fix.attPayloads[fix.attIDs[0]]) {
			t.Fatalf("%s restored attachment mismatch: name=%q body=%q", name, attName, attBody)
		}
		searchMatches, err := postgres.NewMemorySearchRepo(restorePool, ring).FindMatches(ctx, memoryports.SearchScope{ThreadIDs: []int64{rThreadID}}, domain.MemorySearchQuery{
			Scope: domain.MemorySearchScopeMessages,
			Terms: []domain.MemorySearchTerm{{Words: []string{"velvetbeacon"}}},
			Limit: 10,
		})
		if err != nil || len(searchMatches) != 1 {
			t.Fatalf("%s restored search = (%+v, %v)", name, searchMatches, err)
		}
	}
}
