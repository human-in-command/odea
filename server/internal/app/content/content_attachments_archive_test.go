package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type attachmentArchiveStubRepo struct {
	target    contentports.AttachmentArchiveTarget
	getErr    error
	updateErr error
	updated   bool
	lastAt    *time.Time
	lastBy    *string
}

func (r *attachmentArchiveStubRepo) GetAttachmentArchiveTarget(_ context.Context, _, _ int64) (contentports.AttachmentArchiveTarget, error) {
	if r.getErr != nil {
		return contentports.AttachmentArchiveTarget{}, r.getErr
	}
	return r.target, nil
}

func (r *attachmentArchiveStubRepo) UpdateAttachmentArchiveState(_ context.Context, _, _ int64, archivedAt *time.Time, archivedBy *string) error {
	r.updated = true
	r.lastAt = archivedAt
	r.lastBy = archivedBy
	return r.updateErr
}

func TestArchiveAttachment(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	t.Run("not found maps to code attachment missing", func(t *testing.T) {
		t.Parallel()
		svc := NewService(nil, Stores{Threads: personalThreads{ownerUserID: 1}, AttachmentArchive: &attachmentArchiveStubRepo{getErr: domain.ErrNotFound}}, nil, clk, domain.SecretKeyRing{})
		_, err := svc.ArchiveAttachment(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20, 5, "operator", true)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 {
			t.Fatalf("expected 404 refusal, got %v", err)
		}
	})

	t.Run("session non-uploader is forbidden", func(t *testing.T) {
		t.Parallel()
		repo := &attachmentArchiveStubRepo{target: contentports.AttachmentArchiveTarget{Name: "a.txt", CreatedBy: 99}}
		svc := NewService(nil, Stores{Threads: personalThreads{ownerUserID: 1}, AttachmentArchive: repo}, nil, clk, domain.SecretKeyRing{})
		_, err := svc.ArchiveAttachment(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 5}, 10, 20, 5, "bot", true)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 {
			t.Fatalf("expected 403 refusal, got %v", err)
		}
		if repo.updated {
			t.Fatal("expected no repository update on forbidden")
		}
	})

	t.Run("already archived skips update", func(t *testing.T) {
		t.Parallel()
		prevAt := now.Add(-time.Hour)
		prevBy := "alice"
		repo := &attachmentArchiveStubRepo{
			target: contentports.AttachmentArchiveTarget{Name: "a.txt", CreatedBy: 5, ArchivedAt: &prevAt, ArchivedBy: &prevBy},
		}
		svc := NewService(nil, Stores{Threads: personalThreads{ownerUserID: 1}, AttachmentArchive: repo}, nil, clk, domain.SecretKeyRing{})
		res, err := svc.ArchiveAttachment(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 5}, 10, 20, 5, "alice", true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Already || !res.Archived || repo.updated {
			t.Fatalf("unexpected result: %+v (updated=%v)", res, repo.updated)
		}
	})

	t.Run("archive and restore update markers", func(t *testing.T) {
		t.Parallel()
		repo := &attachmentArchiveStubRepo{target: contentports.AttachmentArchiveTarget{Name: "a.txt", CreatedBy: 5}}
		svc := NewService(nil, Stores{Threads: personalThreads{ownerUserID: 1}, AttachmentArchive: repo}, nil, clk, domain.SecretKeyRing{})
		res, err := svc.ArchiveAttachment(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20, 7, "operator", true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Already || !res.Archived || !repo.updated || repo.lastAt == nil || !repo.lastAt.Equal(now) || repo.lastBy == nil || *repo.lastBy != "operator" {
			t.Fatalf("unexpected archive result: %+v", res)
		}

		repo.target.ArchivedAt = repo.lastAt
		repo.target.ArchivedBy = repo.lastBy
		repo.updated = false
		res2, err := svc.ArchiveAttachment(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20, 7, "operator", false)
		if err != nil {
			t.Fatalf("unexpected restore error: %v", err)
		}
		if res2.Already || res2.Archived || !repo.updated || repo.lastAt != nil || repo.lastBy != nil {
			t.Fatalf("unexpected restore result: %+v", res2)
		}
	})
}
