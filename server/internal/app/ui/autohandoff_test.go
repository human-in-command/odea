package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubUIAutoHandoffRepo struct {
	row          uiports.UIAutoHandoffSettingsRow
	rowErr       error
	today        int64
	todayErr     error
	updated      uiports.UIAutoHandoffSettingsUpdate
	updatedPlain bool
	updatedTx    bool
}

func (s *stubUIAutoHandoffRepo) GetAutoHandoffSettingsRow(context.Context, int64) (uiports.UIAutoHandoffSettingsRow, error) {
	return s.row, s.rowErr
}
func (s *stubUIAutoHandoffRepo) CountTodayAutoHandoffs(context.Context, int64, time.Time) (int64, error) {
	return s.today, s.todayErr
}
func (s *stubUIAutoHandoffRepo) UpdateAutoHandoffSettings(_ context.Context, _ int64, u uiports.UIAutoHandoffSettingsUpdate) error {
	s.updated = u
	s.updatedPlain = true
	return nil
}
func (s *stubUIAutoHandoffRepo) UpdateAutoHandoffSettingsWithWakeupResumeTx(
	_ context.Context,
	_ int64,
	_ bool,
	u uiports.UIAutoHandoffSettingsUpdate,
	_ time.Time,
	_ func([]domain.PausedWakeup) []domain.WakeupResumeAction,
) error {
	s.updated = u
	s.updatedTx = true
	return nil
}

func TestUIAutoHandoffService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	t.Run("get settings falls back to defaults on ErrNotFound", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{AutoHandoff: &stubUIAutoHandoffRepo{rowErr: domain.ErrNotFound, today: 4}}, ports.NewFakeClock(now), "test")
		got, err := svc.GetAutoHandoffSettings(context.Background(), 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Threshold != domain.DefaultAutoSuccessorThreshold || got.Today != 4 {
			t.Fatalf("unexpected settings: %+v", got)
		}
	})

	t.Run("update rejects empty payload", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{AutoHandoff: &stubUIAutoHandoffRepo{}}, ports.NewFakeClock(now), "test")
		err := svc.UpdateAutoHandoffSettings(context.Background(), op, uiports.UIAutoHandoffSettingsUpdate{}, time.UTC)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != http.StatusUnprocessableEntity || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("got err=%v, want 422 invalid_field", err)
		}
	})

	t.Run("update uses tx path when wakeups_paused is provided", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIAutoHandoffRepo{}
		svc := NewService(Stores{AutoHandoff: repo}, ports.NewFakeClock(now), "test")
		paused := false
		if err := svc.UpdateAutoHandoffSettings(context.Background(), op, uiports.UIAutoHandoffSettingsUpdate{WakeupsPaused: &paused}, time.UTC); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !repo.updatedTx || repo.updatedPlain {
			t.Fatalf("expected tx update, got plain=%v tx=%v", repo.updatedPlain, repo.updatedTx)
		}
	})
}
