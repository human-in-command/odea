package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIDataMarksRepo struct {
	owned         bool
	appliedStates map[string]string
	appliedBy     string
	appliedAt     time.Time
	marks         map[int64]uiports.AccountMarks
}

func (s *stubUIDataMarksRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]uiports.AccountMarks, error) {
	return s.marks, nil
}
func (s *stubUIDataMarksRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return s.owned, nil
}
func (s *stubUIDataMarksRepo) ApplyToolAccountMarks(_ context.Context, _ int64, states map[string]string, now time.Time, decidedBy string) error {
	s.appliedStates = states
	s.appliedAt = now
	s.appliedBy = decidedBy
	return nil
}

func TestSetToolAccountMarksParity(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "louis"}

	t.Run("rejects empty payload", func(t *testing.T) {
		svc := NewService(Stores{DataMarks: &stubUIDataMarksRepo{}}, clk, "test")
		_, err := svc.SetToolAccountMarks(context.Background(), actor, 10, nil, nil)
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("rejects invalid zdr value", func(t *testing.T) {
		bad := "maybe"
		svc := NewService(Stores{DataMarks: &stubUIDataMarksRepo{}}, clk, "test")
		_, err := svc.SetToolAccountMarks(context.Background(), actor, 10, &bad, nil)
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("returns ErrNotFound when account is not owned", func(t *testing.T) {
		zdr := "yes"
		svc := NewService(Stores{DataMarks: &stubUIDataMarksRepo{owned: false}}, clk, "test")
		_, err := svc.SetToolAccountMarks(context.Background(), actor, 10, &zdr, nil)
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("applies confirmed and excluded states", func(t *testing.T) {
		zdr := "yes"
		sup := false
		repo := &stubUIDataMarksRepo{
			owned: true,
			marks: map[int64]uiports.AccountMarks{10: {ZDR: domain.ZDRMarkYes, Supervised: false}},
		}
		svc := NewService(Stores{DataMarks: repo}, clk, "test")
		got, err := svc.SetToolAccountMarks(context.Background(), actor, 10, &zdr, &sup)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got.ZDR != domain.ZDRMarkYes || got.Supervised {
			t.Fatalf("got = %+v", got)
		}
		if repo.appliedStates["zdr"] != domain.ChoiceStateConfirmed || repo.appliedStates["supervised"] != domain.ChoiceStateExcluded || repo.appliedBy != "louis" {
			t.Fatalf("applied = %+v by %q", repo.appliedStates, repo.appliedBy)
		}
	})
}
