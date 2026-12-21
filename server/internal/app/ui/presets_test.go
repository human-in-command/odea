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
)

type stubUIPresetsRepo struct {
	presets       []uiports.UIPresetRow
	createCalled  bool
	updateCalled  bool
	deletedResult bool
}

var _ uiports.UIPresetsRepository = (*stubUIPresetsRepo)(nil)

func (s *stubUIPresetsRepo) ListUIPresets(context.Context, int64) ([]uiports.UIPresetRow, error) {
	return s.presets, nil
}

func (s *stubUIPresetsRepo) CreateUIPreset(_ context.Context, _ int64, title, content string, place domain.PresetPlace, now time.Time) (uiports.UIPresetRow, error) {
	s.createCalled = true
	return uiports.UIPresetRow{
		ID:        1,
		Title:     title,
		Content:   content,
		Place:     place,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (s *stubUIPresetsRepo) GetUIPreset(_ context.Context, id, _ int64) (uiports.UIPresetRow, error) {
	for _, p := range s.presets {
		if p.ID == id {
			return p, nil
		}
	}
	return uiports.UIPresetRow{}, domain.ErrNotFound
}

func (s *stubUIPresetsRepo) UpdateUIPreset(_ context.Context, id, _ int64, title, content string, place domain.PresetPlace, updatedAt time.Time) error {
	s.updateCalled = true
	for i := range s.presets {
		if s.presets[i].ID == id {
			s.presets[i].Title = title
			s.presets[i].Content = content
			s.presets[i].Place = place
			s.presets[i].UpdatedAt = updatedAt
		}
	}
	return nil
}

func (s *stubUIPresetsRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return s.deletedResult, nil
}

func TestUIPresetsCRUDValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIPresetsRepo{
		presets: []uiports.UIPresetRow{
			{ID: 7, Title: "Existing", Content: "Body", Place: "thread", CreatedAt: now, UpdatedAt: now},
		},
		deletedResult: true,
	}
	svc := NewService(Stores{Presets: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}

	if _, err := svc.CreatePreset(context.Background(), alice, "bad\ntitle", "body", ""); err == nil {
		t.Fatal("expected multiline title refusal")
	} else {
		var r *domain.Refusal
		if !errors.As(err, &r) || r.HTTPStatus() != http.StatusUnprocessableEntity {
			t.Fatalf("unexpected refusal: %v", err)
		}
	}

	created, err := svc.CreatePreset(context.Background(), alice, "  Hello  ", "  Content  ", "")
	if err != nil {
		t.Fatalf("CreatePreset: %v", err)
	}
	if !repo.createCalled || created.Title != "Hello" || created.Place != domain.PresetPlaceThread {
		t.Fatalf("unexpected created preset: %+v", created)
	}

	unchanged, err := svc.PatchPreset(context.Background(), alice, 7, nil, nil, nil)
	if err != nil {
		t.Fatalf("PatchPreset no-op: %v", err)
	}
	if repo.updateCalled || unchanged.Title != "Existing" {
		t.Fatalf("expected no-op patch without update, got updateCalled=%v %+v", repo.updateCalled, unchanged)
	}

	if _, err := svc.PatchPreset(context.Background(), alice, 99, nil, nil, nil); err == nil {
		t.Fatal("expected not found for missing preset")
	} else {
		var r *domain.Refusal
		if !errors.As(err, &r) || r.HTTPStatus() != http.StatusNotFound {
			t.Fatalf("unexpected refusal: %v", err)
		}
	}

	newPlace := "FOR_YOU"
	patched, err := svc.PatchPreset(context.Background(), alice, 7, nil, nil, &newPlace)
	if err != nil {
		t.Fatalf("PatchPreset place: %v", err)
	}
	if !repo.updateCalled || patched.Place != domain.PresetPlaceForYou {
		t.Fatalf("expected updated place, got %+v", patched)
	}

	if err := svc.DeletePreset(context.Background(), alice, 7); err != nil {
		t.Fatalf("DeletePreset: %v", err)
	}
	repo.deletedResult = false
	if err := svc.DeletePreset(context.Background(), alice, 7); err == nil {
		t.Fatal("expected not found on second delete")
	}
}
