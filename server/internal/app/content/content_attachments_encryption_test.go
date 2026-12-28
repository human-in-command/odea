package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/s3"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type memAttachmentRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	mu          sync.Mutex
	nextID      int64
	nextMsgID   int64
	attachments map[int64]domain.Attachment
	messages    []string
}

func newMemAttachmentRepo() *memAttachmentRepo {
	return &memAttachmentRepo{
		nextID:      1,
		nextMsgID:   100,
		attachments: make(map[int64]domain.Attachment),
	}
}

func (r *memAttachmentRepo) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *memAttachmentRepo) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *memAttachmentRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := int64(2)
	return domain.ThreadSummary{ID: threadID, State: "open", Scope: "personal", OwnerUserID: &owner}, nil
}

func (r *memAttachmentRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *memAttachmentRepo) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 7, nil
}

func (r *memAttachmentRepo) AppendThreadMessage(_ context.Context, _ domain.ThreadSummary, _ string, _, _, _, _ *int64, content string, _ *int64, _ *string, _ json.RawMessage, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextMsgID++
	r.messages = append(r.messages, content)
	return r.nextMsgID, nil
}

func (r *memAttachmentRepo) AppendThreadSystemMessage(context.Context, domain.ThreadSummary, *int64, *int64, string, string, json.RawMessage, time.Time) (int64, error) {
	return 0, nil
}

func (r *memAttachmentRepo) CreateAttachment(_ context.Context, att domain.Attachment, now time.Time) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.nextID
	r.nextID++
	att.ID = id
	att.CreatedAt = now
	r.attachments[id] = att
	return att, nil
}

func (r *memAttachmentRepo) GetAttachment(_ context.Context, threadID, attID int64) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	att, ok := r.attachments[attID]
	if !ok || att.ThreadID != threadID {
		return domain.Attachment{}, domain.ErrNotFound
	}
	return att, nil
}

func (r *memAttachmentRepo) ListAttachments(_ context.Context, threadID int64, includeArchived bool, _ int) ([]domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Attachment
	for id := int64(1); id < r.nextID; id++ {
		att, ok := r.attachments[id]
		if !ok || att.ThreadID != threadID {
			continue
		}
		if !includeArchived && att.ArchivedAt != nil {
			continue
		}
		out = append(out, att)
	}
	return out, nil
}

func (r *memAttachmentRepo) GetAttachmentArchiveTarget(_ context.Context, threadID, attID int64) (contentports.AttachmentArchiveTarget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	att, ok := r.attachments[attID]
	if !ok || att.ThreadID != threadID {
		return contentports.AttachmentArchiveTarget{}, domain.ErrNotFound
	}
	var archivedBy *string
	if att.ArchivedBy != "" {
		b := att.ArchivedBy
		archivedBy = &b
	}
	return contentports.AttachmentArchiveTarget{
		Name:         att.Name,
		ContentKeyID: att.ContentKeyID,
		CreatedBy:    att.CreatedBy,
		ArchivedAt:   att.ArchivedAt,
		ArchivedBy:   archivedBy,
	}, nil
}

func (r *memAttachmentRepo) UpdateAttachmentArchiveState(_ context.Context, threadID, attID int64, archivedAt *time.Time, archivedBy *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	att, ok := r.attachments[attID]
	if !ok || att.ThreadID != threadID {
		return domain.ErrNotFound
	}
	att.ArchivedAt = archivedAt
	if archivedBy != nil {
		att.ArchivedBy = *archivedBy
	} else {
		att.ArchivedBy = ""
	}
	r.attachments[attID] = att
	return nil
}

func TestUploadAndDownloadAttachmentEncrypted(t *testing.T) {
	t.Parallel()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("11", 32))
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	repo := newMemAttachmentRepo()
	objStore := s3.NewMemoryObjectStore()
	clk := ports.NewFakeClock(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))

	svc := NewService(repo, Stores{
		Threads:           repo,
		ThreadAgents:      repo,
		ThreadMessages:    repo,
		Attachments:       repo,
		AttachmentArchive: repo,
	}, objStore, clk, ring)
	svc.SetContentEncryption(domain.ContentEncryptionOn)

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "alice"}
	payload := bytes.Repeat([]byte("confidential attachment bytes - "), 4096)
	wantSum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(wantSum[:])

	att, err := svc.UploadAttachment(context.Background(), actor, 15, UploadAttachmentInput{
		Name: "classified-plan.txt",
		Body: bytes.NewReader(payload),
		Size: -1,
	})
	if err != nil {
		t.Fatalf("UploadAttachment: %v", err)
	}
	if att.Name != "classified-plan.txt" {
		t.Fatalf("returned Name = %q, want classified-plan.txt", att.Name)
	}
	if att.SizeBytes != int64(len(payload)) || att.SHA256 != wantSHA {
		t.Fatalf("metadata = (size=%d sha=%s), want (size=%d sha=%s)", att.SizeBytes, att.SHA256, len(payload), wantSHA)
	}
	if att.ContentKeyID == nil || *att.ContentKeyID != "v1" {
		t.Fatalf("ContentKeyID = %v, want v1", att.ContentKeyID)
	}

	storedRow := repo.attachments[att.ID]
	if strings.Contains(storedRow.Name, "classified-plan") {
		t.Fatalf("DB attachments.name leaks plaintext: %q", storedRow.Name)
	}

	rawObj, rawMeta, err := objStore.Get(context.Background(), att.ObjectKey)
	if err != nil {
		t.Fatalf("raw objStore.Get: %v", err)
	}
	cipherBytes, err := io.ReadAll(rawObj)
	_ = rawObj.Close()
	if err != nil {
		t.Fatalf("read raw object: %v", err)
	}
	if !rawMeta.Encrypted {
		t.Fatal("expected object store meta.Encrypted = true")
	}
	if bytes.Contains(cipherBytes, []byte("confidential attachment bytes")) {
		t.Fatal("object store ciphertext contains plaintext")
	}
	if _, err := objStore.PresignGet(context.Background(), att.ObjectKey, time.Minute); !errors.Is(err, ports.ErrPresignEncrypted) {
		t.Fatalf("PresignGet = %v, want ErrPresignEncrypted", err)
	}

	dlAtt, dlRC, err := svc.DownloadAttachment(context.Background(), actor, 15, att.ID)
	if err != nil {
		t.Fatalf("DownloadAttachment: %v", err)
	}
	defer func() { _ = dlRC.Close() }()
	if dlAtt.Name != "classified-plan.txt" {
		t.Fatalf("dlAtt.Name = %q, want classified-plan.txt", dlAtt.Name)
	}
	rs, ok := dlRC.(io.ReadSeeker)
	if !ok {
		t.Fatal("expected decrypted stream to implement io.ReadSeeker")
	}
	if _, err := rs.Seek(70000, io.SeekStart); err != nil {
		t.Fatalf("Seek range: %v", err)
	}
	part := make([]byte, 512)
	if _, err := io.ReadFull(rs, part); err != nil {
		t.Fatalf("ReadFull range: %v", err)
	}
	if !bytes.Equal(part, payload[70000:70512]) {
		t.Fatal("range read mismatch on decrypted stream")
	}
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek start: %v", err)
	}
	fullGot, err := io.ReadAll(rs)
	if err != nil {
		t.Fatalf("ReadAll decrypted: %v", err)
	}
	if !bytes.Equal(fullGot, payload) {
		t.Fatal("decrypted full download mismatch")
	}

	listed, err := svc.ListAttachments(context.Background(), actor, 15, false, 50)
	if err != nil || len(listed) != 1 || listed[0].Name != "classified-plan.txt" {
		t.Fatalf("ListAttachments = (%+v, %v)", listed, err)
	}
	archRes, err := svc.ArchiveAttachment(context.Background(), actor, 15, att.ID, 7, "alice", true)
	if err != nil || archRes.Name != "classified-plan.txt" {
		t.Fatalf("ArchiveAttachment = (%+v, %v)", archRes, err)
	}

	plainPayload := []byte("legacy plain text attachment")
	plainSum := sha256.Sum256(plainPayload)
	plainMeta, err := objStore.Put(context.Background(), "threads/15/legacy.txt", "text/plain", int64(len(plainPayload)), bytes.NewReader(plainPayload))
	if err != nil {
		t.Fatalf("Put plain: %v", err)
	}
	legacyAtt, err := repo.CreateAttachment(context.Background(), domain.Attachment{
		ThreadID:    15,
		Name:        "legacy.txt",
		ContentType: "text/plain",
		SizeBytes:   int64(len(plainPayload)),
		SHA256:      hex.EncodeToString(plainSum[:]),
		ObjectKey:   plainMeta.Key,
		CreatedBy:   7,
	}, clk.Now().UTC())
	if err != nil {
		t.Fatalf("seed legacy: %v", err)
	}
	gotLegacy, legacyRC, err := svc.DownloadAttachment(context.Background(), actor, 15, legacyAtt.ID)
	if err != nil {
		t.Fatalf("DownloadAttachment legacy: %v", err)
	}
	legacyBytes, _ := io.ReadAll(legacyRC)
	_ = legacyRC.Close()
	if gotLegacy.Name != "legacy.txt" || !bytes.Equal(legacyBytes, plainPayload) {
		t.Fatalf("legacy download mismatch: name=%q bytes=%q", gotLegacy.Name, legacyBytes)
	}

	if _, err := objStore.PutEncrypted(context.Background(), att.ObjectKey, int64(len(cipherBytes)-5), bytes.NewReader(cipherBytes[:len(cipherBytes)-5])); err != nil {
		t.Fatalf("overwrite truncated object: %v", err)
	}
	if _, badRC, err := svc.DownloadAttachment(context.Background(), actor, 15, att.ID); err == nil {
		_ = badRC.Close()
		t.Fatal("expected DownloadAttachment to refuse truncated encrypted object")
	}
}
