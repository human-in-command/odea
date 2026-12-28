package ui

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIThreadSettingsRepo struct {
	pinKind      string
	pinNote      *string
	colorSlot    int
	colorHex     string
	colorSetBy   string
	dismissFound bool
}

var (
	_ uiports.UIThreadSettingsRepository    = (*stubUIThreadSettingsRepo)(nil)
	_ uiports.UIRepoColorsRepository        = (*stubUIThreadSettingsRepo)(nil)
	_ uiports.UIJoinRequestsWriteRepository = (*stubUIThreadSettingsRepo)(nil)
)

func (s *stubUIThreadSettingsRepo) PinThread(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubUIThreadSettingsRepo) SetThreadPinMark(_ context.Context, _ int64, _ int64, kind string, note *string, now time.Time) (time.Time, error) {
	s.pinKind = kind
	s.pinNote = note
	return now, nil
}
func (s *stubUIThreadSettingsRepo) UnpinThread(context.Context, int64, int64) error { return nil }
func (s *stubUIThreadSettingsRepo) SetRepoColorSlot(_ context.Context, _ int64, _ string, slot int, setBy string, _ time.Time) error {
	s.colorSlot = slot
	s.colorSetBy = setBy
	return nil
}
func (s *stubUIThreadSettingsRepo) SetRepoCustomColor(_ context.Context, _ int64, _ string, hexColor, setBy string, _ time.Time) error {
	s.colorHex = hexColor
	s.colorSetBy = setBy
	return nil
}
func (s *stubUIThreadSettingsRepo) DismissJoinRequest(context.Context, int64, int64) (bool, error) {
	return s.dismissFound, nil
}
func TestSetThreadPinMarkValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	repo := &stubUIThreadSettingsRepo{}
	svc := NewService(Stores{ThreadSettings: repo, RepoColors: repo, JoinRequestsWrite: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}

	note := "waiting   for   review"
	res, err := svc.SetThreadPinMark(context.Background(), alice, 10, "attente", &note)
	if err != nil {
		t.Fatalf("SetThreadPinMark unexpected error: %v", err)
	}
	if res.Kind != "waiting" || res.Pinned || res.Note == nil || *res.Note != "waiting for review" {
		t.Fatalf("unexpected pin mark result: %+v", res)
	}

	_, err = svc.SetThreadPinMark(context.Background(), alice, 10, "epingle", &note)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)

	longNote := strings.Repeat("a", 121)
	_, err = svc.SetThreadPinMark(context.Background(), alice, 10, "waiting", &longNote)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)

	_, err = svc.SetThreadPinMark(context.Background(), alice, 10, "unknown", nil)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
}

func TestSetNetworkColorAndJoinRequests(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	repo := &stubUIThreadSettingsRepo{}
	svc := NewService(Stores{ThreadSettings: repo, RepoColors: repo, JoinRequestsWrite: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	_, err := svc.SetNetworkColor(context.Background(), alice, " ", intPtr(1), nil)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	hex := "#AABBCC"
	_, err = svc.SetNetworkColor(context.Background(), alice, "agora", intPtr(1), &hex)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	_, err = svc.SetNetworkColor(context.Background(), alice, "agora", intPtr(networkColorPaletteSize), nil)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	badHex := "#12345z"
	_, err = svc.SetNetworkColor(context.Background(), alice, "agora", nil, &badHex)
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)

	res, err := svc.SetNetworkColor(context.Background(), alice, "agora", nil, &hex)
	if err != nil || res.Color == nil || *res.Color != "#aabbcc" || repo.colorSetBy != "interface" {
		t.Fatalf("unexpected SetNetworkColor result: %+v, err=%v", res, err)
	}

	assertRefusalStatus(t, svc.DismissJoinRequest(context.Background(), alice, 42), http.StatusNotFound)

	repo.dismissFound = true
	if err := svc.DismissJoinRequest(context.Background(), alice, 42); err != nil {
		t.Fatalf("DismissJoinRequest unexpected error: %v", err)
	}
}
