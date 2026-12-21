package ui

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type stubUIForgeAliasesRepo struct {
	items         []domain.ForgeAliasRow
	listErr       error
	upsertID      int64
	upsertAt      time.Time
	upsertErr     error
	gotUserID     int64
	gotAlias      string
	gotCanonical  string
	gotCreatedBy  string
	deleted       bool
	deleteErr     error
	gotDeleteID   int64
	gotDeleteUser int64
}

func (s *stubUIForgeAliasesRepo) ListUIForgeAliases(_ context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error) {
	s.gotUserID = ownerUserID
	return s.items, s.listErr
}

func (s *stubUIForgeAliasesRepo) UpsertUIForgeAlias(_ context.Context, ownerUserID int64, aliasHost, canonicalHost, createdBy string) (int64, time.Time, error) {
	s.gotUserID = ownerUserID
	s.gotAlias = aliasHost
	s.gotCanonical = canonicalHost
	s.gotCreatedBy = createdBy
	return s.upsertID, s.upsertAt, s.upsertErr
}

func (s *stubUIForgeAliasesRepo) DeleteUIForgeAlias(_ context.Context, aliasID, ownerUserID int64) (bool, error) {
	s.gotDeleteID = aliasID
	s.gotDeleteUser = ownerUserID
	return s.deleted, s.deleteErr
}

func TestUIForgeAliasesService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	t.Run("requires operator", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{ForgeAliases: &stubUIForgeAliasesRepo{}}, ports.NewFakeClock(now), "test")
		if _, err := svc.ListUIForgeAliases(context.Background(), domain.Actor{}); err == nil {
			t.Fatal("expected error for unauthenticated actor")
		}
	})

	t.Run("normalizes and falls back created_by", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIForgeAliasesRepo{upsertID: 9, upsertAt: now}
		svc := NewService(Stores{ForgeAliases: repo}, ports.NewFakeClock(now), "test")
		row, err := svc.UpsertUIForgeAlias(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 11}, "  Git.Example.Test ", " GitHub.com ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotAlias != "git.example.test" || repo.gotCanonical != "github.com" || repo.gotCreatedBy != "operator" {
			t.Fatalf("got (%q, %q, %q)", repo.gotAlias, repo.gotCanonical, repo.gotCreatedBy)
		}
		if row.ID != 9 || row.CreatedAt != now {
			t.Fatalf("unexpected row: %+v", row)
		}
	})

	t.Run("rejects invalid host length", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{ForgeAliases: &stubUIForgeAliasesRepo{}}, ports.NewFakeClock(now), "test")
		_, err := svc.UpsertUIForgeAlias(context.Background(), op, strings.Repeat("a", 256), "github.com")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != http.StatusUnprocessableEntity || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("got err=%v, want 422 invalid_field", err)
		}
	})

	t.Run("delete returns not found when zero rows affected", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{ForgeAliases: &stubUIForgeAliasesRepo{deleted: false}}, ports.NewFakeClock(now), "test")
		err := svc.DeleteUIForgeAlias(context.Background(), op, 42)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != http.StatusNotFound || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("got err=%v, want 404 not_found", err)
		}
	})

	t.Run("delete succeeds when row deleted", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIForgeAliasesRepo{deleted: true}
		svc := NewService(Stores{ForgeAliases: repo}, ports.NewFakeClock(now), "test")
		if err := svc.DeleteUIForgeAlias(context.Background(), op, 42); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotDeleteID != 42 || repo.gotDeleteUser != 7 {
			t.Fatalf("got delete (%d, %d)", repo.gotDeleteID, repo.gotDeleteUser)
		}
	})
}
