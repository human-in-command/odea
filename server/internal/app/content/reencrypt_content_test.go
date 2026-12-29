package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"testing"

	"odea/server/internal/adapters/s3"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type fakeContentRow struct {
	id       int64
	threadID int64
	value    string
	keyID    *string
}

type fakeContentReencryptStore struct {
	tables        map[string][]fakeContentRow
	attachments   []domain.Attachment
	failSwapID    int64
	dropSwapID    int64
	tableCalls    int
	failTableCall int
}

func (s *fakeContentReencryptStore) ReencryptTableBatch(
	_ context.Context,
	table string,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	s.tableCalls++
	if s.failTableCall > 0 && s.tableCalls >= s.failTableCall {
		return contentports.ContentBatchResult{}, errors.New("simulated batch failure")
	}
	rows := s.tables[table]
	res := contentports.ContentBatchResult{NextCursor: cursor}
	for idx := range rows {
		row := &rows[idx]
		if row.id <= cursor.ID {
			continue
		}
		if actionableOnly && !isRowActionable(target, ring, row.keyID) {
			continue
		}
		res.Scanned++
		res.NextCursor.ID = row.id
		scope := domain.ThreadContentScope(table, "body", row.threadID)
		if target == domain.ContentReencryptTargetPlain {
			if row.keyID == nil {
				res.Current++
			} else {
				plain, err := domain.OpenContent(ring, scope, *row.keyID, row.value)
				if err != nil {
					res.Unreadable++
				} else {
					row.value = plain
					row.keyID = nil
					res.Decrypted++
				}
			}
		} else {
			if row.keyID == nil {
				sealed, err := domain.SealContent(ring, scope, row.value)
				if err != nil {
					return res, err
				}
				keyID := sealed.KeyID
				row.value = sealed.Value
				row.keyID = &keyID
				res.Resealed++
			} else {
				plain, err := domain.OpenContent(ring, scope, *row.keyID, row.value)
				if err != nil {
					res.Unreadable++
				} else if *row.keyID == ring.ActiveKeyID {
					res.Current++
				} else {
					sealed, err := domain.SealContent(ring, scope, plain)
					if err != nil {
						return res, err
					}
					keyID := sealed.KeyID
					row.value = sealed.Value
					row.keyID = &keyID
					res.Resealed++
				}
			}
		}
		if res.Scanned >= limit {
			break
		}
	}
	return res, nil
}

func isRowActionable(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, keyID *string) bool {
	if target == domain.ContentReencryptTargetPlain {
		if keyID == nil {
			return false
		}
		_, known := ring.Keys[*keyID]
		return known
	}
	if keyID == nil {
		return true
	}
	if *keyID == ring.ActiveKeyID {
		return false
	}
	_, known := ring.Keys[*keyID]
	return known
}

func (s *fakeContentReencryptStore) ListAttachmentsForReencrypt(
	_ context.Context,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	afterID int64,
	limit int,
	actionableOnly bool,
) ([]domain.Attachment, error) {
	var out []domain.Attachment
	for _, att := range s.attachments {
		if att.ID <= afterID {
			continue
		}
		if actionableOnly && !isRowActionable(target, ring, att.ContentKeyID) {
			continue
		}
		out = append(out, att)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *fakeContentReencryptStore) SwapAttachmentEncryption(
	_ context.Context,
	attID int64,
	expectedObjectKey string,
	expectedKeyID *string,
	nextName string,
	nextObjectKey string,
	nextKeyID *string,
) (bool, error) {
	if s.failSwapID == attID {
		return false, errors.New("swap tx failed")
	}
	if s.dropSwapID == attID {
		return false, nil
	}
	for idx := range s.attachments {
		att := &s.attachments[idx]
		if att.ID != attID {
			continue
		}
		if att.ObjectKey != expectedObjectKey || !sameOptStr(att.ContentKeyID, expectedKeyID) {
			return false, nil
		}
		att.Name = nextName
		att.ObjectKey = nextObjectKey
		att.ContentKeyID = nextKeyID
		return true, nil
	}
	return false, nil
}

func sameOptStr(left, right *string) bool {
	if left == nil && right == nil {
		return true
	}
	if left == nil || right == nil {
		return false
	}
	return *left == *right
}

type failingPutObjectStore struct {
	ports.ObjectStore
	failPutEncrypted bool
}

func (f *failingPutObjectStore) PutEncrypted(ctx context.Context, key string, size int64, body io.Reader) (ports.ObjectMeta, error) {
	if f.failPutEncrypted {
		_, _ = io.Copy(io.Discard, body)
		return ports.ObjectMeta{}, errors.New("s3 put failed")
	}
	return f.ObjectStore.PutEncrypted(ctx, key, size, body)
}

func seedPlainAttachment(t *testing.T, objects *s3.MemoryObjectStore, id, threadID int64, name, contentType string, payload []byte) domain.Attachment {
	t.Helper()
	sum := sha256.Sum256(payload)
	objectKey := "threads/" + name
	if _, err := objects.Put(context.Background(), objectKey, contentType, int64(len(payload)), bytes.NewReader(payload)); err != nil {
		t.Fatalf("seed object %s: %v", name, err)
	}
	return domain.Attachment{
		ID:          id,
		ThreadID:    threadID,
		Name:        name,
		ContentType: contentType,
		SizeBytes:   int64(len(payload)),
		SHA256:      hex.EncodeToString(sum[:]),
		ObjectKey:   objectKey,
	}
}

func readAttachmentBytes(t *testing.T, objects ports.ObjectStore, ring domain.SecretKeyRing, att domain.Attachment) ([]byte, ports.ObjectMeta) {
	t.Helper()
	src, meta, err := objects.Get(context.Background(), att.ObjectKey)
	if err != nil {
		t.Fatalf("get attachment %d (%s): %v", att.ID, att.ObjectKey, err)
	}
	defer func() { _ = src.Close() }()
	reader := io.ReadCloser(src)
	if att.ContentKeyID != nil {
		scope := domain.AttachmentStreamScope{ThreadID: att.ThreadID, ObjectKey: att.ObjectKey}
		opened, err := domain.OpenEncryptedAttachmentStream(ring, *att.ContentKeyID, scope, att.SizeBytes, meta.SizeBytes, src)
		if err != nil {
			t.Fatalf("open encrypted attachment %d: %v", att.ID, err)
		}
		reader = opened
		defer func() { _ = opened.Close() }()
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read attachment %d: %v", att.ID, err)
	}
	return raw, meta
}

func TestContentReencryptInterruptResumeRotateAndReturnToPlain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ringV1 := reencryptRing(t, "v1", "a1", "")
	ringV2 := newRing(t)
	ringV2Alone := reencryptRing(t, "v2", "b2", "")

	objects := s3.NewMemoryObjectStore()
	attPayloads := map[int64][]byte{
		1: []byte("first attachment payload"),
		2: []byte("second attachment payload"),
		3: []byte("third attachment payload"),
	}
	contentStore := &fakeContentReencryptStore{
		tables: map[string][]fakeContentRow{
			"messages": {
				{id: 1, threadID: 10, value: "alpha"},
				{id: 2, threadID: 10, value: "beta"},
				{id: 3, threadID: 10, value: "gamma"},
				{id: 4, threadID: 10, value: "delta"},
				{id: 5, threadID: 10, value: "epsilon"},
			},
		},
		attachments: []domain.Attachment{
			seedPlainAttachment(t, objects, 1, 10, "doc-1.txt", "text/plain", attPayloads[1]),
			seedPlainAttachment(t, objects, 2, 10, "doc-2.txt", "text/plain", attPayloads[2]),
			seedPlainAttachment(t, objects, 3, 10, "doc-3.txt", "text/plain", attPayloads[3]),
		},
	}

	hookErr := errors.New("stop after first messages batch")
	interrupted := NewReencryptor(directTx{}, nil, ringV1).
		WithContentStore(contentStore).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2).
		WithAfterBatchHook(func(table string, _ ReencryptReport) error {
			if table == "messages" {
				return hookErr
			}
			return nil
		})
	partial, err := interrupted.Run(ctx)
	if !errors.Is(err, hookErr) || partial.Resealed != 2 {
		t.Fatalf("interrupted run = (%+v, %v), want 2 resealed + hookErr", partial, err)
	}

	resumed := NewReencryptor(directTx{}, nil, ringV1).
		WithContentStore(contentStore).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	second, err := resumed.Run(ctx)
	if err != nil {
		t.Fatalf("resumed run: %v", err)
	}
	if second.Resealed != 6 || second.Current != 2 || second.Unreadable != 0 {
		t.Fatalf("resumed report = %+v, want resealed=6 current=2 unreadable=0", second)
	}

	for idx, want := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
		row := contentStore.tables["messages"][idx]
		if row.keyID == nil || *row.keyID != "v1" || row.value == want {
			t.Fatalf("row %d not encrypted under v1: %+v", row.id, row)
		}
		opened, err := domain.OpenContent(ringV1, domain.ThreadContentScope("messages", "body", row.threadID), *row.keyID, row.value)
		if err != nil || opened != want {
			t.Fatalf("row %d opened = (%q, %v), want %q", row.id, opened, err, want)
		}
	}
	for _, att := range contentStore.attachments {
		if att.ContentKeyID == nil || *att.ContentKeyID != "v1" {
			t.Fatalf("attachment %d not encrypted under v1: %+v", att.ID, att)
		}
		raw, meta := readAttachmentBytes(t, objects, ringV1, att)
		if !meta.Encrypted || !bytes.Equal(raw, attPayloads[att.ID]) {
			t.Fatalf("attachment %d mismatch: encrypted=%v raw=%q", att.ID, meta.Encrypted, raw)
		}
	}

	oldKeys := make([]string, len(contentStore.attachments))
	for idx, att := range contentStore.attachments {
		oldKeys[idx] = att.ObjectKey
	}

	rotate := NewReencryptor(directTx{}, nil, ringV2).
		WithContentStore(contentStore).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(2)
	rotReport, err := rotate.Run(ctx)
	if err != nil {
		t.Fatalf("rotate run: %v", err)
	}
	if rotReport.Resealed != 8 || rotReport.Unreadable != 0 {
		t.Fatalf("rotate report = %+v, want resealed=8 unreadable=0", rotReport)
	}
	for _, oldKey := range oldKeys {
		if _, err := objects.Head(ctx, oldKey); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("old attachment object %q was not deleted: %v", oldKey, err)
		}
	}
	for _, att := range contentStore.attachments {
		if att.ContentKeyID == nil || *att.ContentKeyID != "v2" {
			t.Fatalf("attachment %d not rotated to v2: %+v", att.ID, att)
		}
		raw, meta := readAttachmentBytes(t, objects, ringV2Alone, att)
		if !meta.Encrypted || !bytes.Equal(raw, attPayloads[att.ID]) {
			t.Fatalf("attachment %d unreadable under v2 alone: %q", att.ID, raw)
		}
		if _, err := domain.DecryptAttachmentName(ringV1, att.ThreadID, att.ContentKeyID, att.Name); err == nil {
			t.Fatalf("attachment %d name unexpectedly opened with removed key v1", att.ID)
		}
	}

	toPlain := NewReencryptor(directTx{}, nil, ringV2Alone).
		WithContentStore(contentStore).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetPlain).
		WithBatchSize(2)
	plainReport, err := toPlain.Run(ctx)
	if err != nil {
		t.Fatalf("return-to-plain run: %v", err)
	}
	if plainReport.Decrypted != 8 || plainReport.Unreadable != 0 {
		t.Fatalf("plain report = %+v, want decrypted=8 unreadable=0", plainReport)
	}
	for idx, want := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
		row := contentStore.tables["messages"][idx]
		if row.keyID != nil || row.value != want {
			t.Fatalf("row %d not returned to plain: %+v", row.id, row)
		}
	}
	for _, att := range contentStore.attachments {
		if att.ContentKeyID != nil {
			t.Fatalf("attachment %d still has key id %q", att.ID, *att.ContentKeyID)
		}
		raw, meta := readAttachmentBytes(t, objects, ringV2Alone, att)
		if meta.Encrypted || meta.ContentType != "text/plain" || !bytes.Equal(raw, attPayloads[att.ID]) {
			t.Fatalf("plain attachment %d mismatch: enc=%v ct=%q raw=%q", att.ID, meta.Encrypted, meta.ContentType, raw)
		}
	}
}

func TestAttachmentCopyOnWriteFailureLeavesOriginalIntact(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ringV1 := reencryptRing(t, "v1", "a1", "")

	baseObjects := s3.NewMemoryObjectStore()
	payload := []byte("immutable-payload")
	att := seedPlainAttachment(t, baseObjects, 1, 7, "plan.txt", "text/plain", payload)
	origKey := att.ObjectKey

	store := &fakeContentReencryptStore{
		tables:      map[string][]fakeContentRow{},
		attachments: []domain.Attachment{att},
		failSwapID:  1,
	}
	swapFailPass := NewReencryptor(directTx{}, nil, ringV1).
		WithContentStore(store).
		WithObjectStore(baseObjects).
		WithTarget(domain.ContentReencryptTargetEncrypt)
	if _, err := swapFailPass.Run(ctx); err == nil {
		t.Fatal("expected swap error")
	}
	if store.attachments[0].ObjectKey != origKey || store.attachments[0].ContentKeyID != nil {
		t.Fatalf("attachment mutated despite swap error: %+v", store.attachments[0])
	}
	raw, meta := readAttachmentBytes(t, baseObjects, ringV1, store.attachments[0])
	if meta.Encrypted || !bytes.Equal(raw, payload) {
		t.Fatalf("original object corrupted after swap error: enc=%v raw=%q", meta.Encrypted, raw)
	}

	store.failSwapID = 0
	store.dropSwapID = 1
	goneReport, err := swapFailPass.Run(ctx)
	if err != nil || goneReport.Gone != 1 {
		t.Fatalf("concurrent delete swap = (%+v, %v), want Gone=1", goneReport, err)
	}

	store.dropSwapID = 0
	putFailObjects := &failingPutObjectStore{ObjectStore: baseObjects, failPutEncrypted: true}
	putFailPass := NewReencryptor(directTx{}, nil, ringV1).
		WithContentStore(store).
		WithObjectStore(putFailObjects).
		WithTarget(domain.ContentReencryptTargetEncrypt)
	if _, err := putFailPass.Run(ctx); err == nil {
		t.Fatal("expected s3 put error")
	}
	if store.attachments[0].ObjectKey != origKey || store.attachments[0].ContentKeyID != nil {
		t.Fatalf("attachment mutated despite s3 put error: %+v", store.attachments[0])
	}
}

func TestRunNextBatchAdvancesIncrementallyAndSkipsLostKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ringV2 := newRing(t)
	lostKey := "v0"
	oldKey := "v1"

	sealedOld, err := domain.SealContent(reencryptRing(t, "v1", "a1", ""), domain.ThreadContentScope("messages", "body", 10), "old-secret-msg")
	if err != nil {
		t.Fatal(err)
	}
	objects := s3.NewMemoryObjectStore()
	contentStore := &fakeContentReencryptStore{
		tables: map[string][]fakeContentRow{
			"messages": {
				{id: 1, threadID: 10, value: "unreadable-cipher", keyID: &lostKey},
				{id: 2, threadID: 10, value: "plain-one"},
				{id: 3, threadID: 10, value: sealedOld.Value, keyID: &oldKey},
			},
		},
		attachments: []domain.Attachment{
			seedPlainAttachment(t, objects, 1, 10, "bg.txt", "text/plain", []byte("bg-body")),
		},
	}
	secretStore := filledStore(t, 2)

	runner := NewReencryptor(directTx{}, secretStore, ringV2).
		WithContentStore(contentStore).
		WithObjectStore(objects).
		WithTarget(domain.ContentReencryptTargetEncrypt).
		WithBatchSize(1)

	firstChanged, err := runner.RunNextBatch(ctx)
	if err != nil || firstChanged != 3 {
		t.Fatalf("first RunNextBatch = (%d, %v), want 3 (2 secrets + 1 message)", firstChanged, err)
	}
	secondChanged, err := runner.RunNextBatch(ctx)
	if err != nil || secondChanged != 1 {
		t.Fatalf("second RunNextBatch = (%d, %v), want 1 (rotated message)", secondChanged, err)
	}
	thirdChanged, err := runner.RunNextBatch(ctx)
	if err != nil || thirdChanged != 1 {
		t.Fatalf("third RunNextBatch = (%d, %v), want 1 (attachment)", thirdChanged, err)
	}
	idleChanged, err := runner.RunNextBatch(ctx)
	if err != nil || idleChanged != 0 {
		t.Fatalf("idle RunNextBatch = (%d, %v), want 0 (lost key skipped)", idleChanged, err)
	}
	if !slices.Contains([]string{"v0"}, *contentStore.tables["messages"][0].keyID) {
		t.Fatalf("lost key row unexpectedly touched: %+v", contentStore.tables["messages"][0])
	}
}
