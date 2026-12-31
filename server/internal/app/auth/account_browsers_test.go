package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
)

type browsersFakeRepo struct {
	authports.BrowserSessions
	keptHash string
	found    bool
	days     []time.Time
}

func (f *browsersFakeRepo) ListBrowserSessions(context.Context, int64, string, time.Time) ([]domain.BrowserSession, error) {
	return nil, nil
}

func (f *browsersFakeRepo) DeleteOtherBrowserSession(_ context.Context, _, _ int64, currentTokenHash string) (bool, error) {
	f.keptHash = currentTokenHash
	return f.found, nil
}

func (f *browsersFakeRepo) DeleteOtherBrowserSessions(_ context.Context, _ int64, currentTokenHash string) (int64, error) {
	f.keptHash = currentTokenHash
	return 2, nil
}

func (f *browsersFakeRepo) RecordBrowserSessionUse(_ context.Context, _ string, day time.Time) error {
	f.days = append(f.days, day)
	return nil
}

func TestBrowserUseIsWrittenOnceADay(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	repo := &browsersFakeRepo{}
	service := NewService(nil, Stores{Browsers: repo}, ports.NewFakeClock(now))
	session := domain.UISession{TokenHash: "hash"}

	service.bestEffortRecordBrowserUse(context.Background(), session, now)
	today := domain.UseDay(now)
	session.LastUsedOn = &today
	service.bestEffortRecordBrowserUse(context.Background(), session, now.Add(time.Hour))

	if len(repo.days) != 1 || !repo.days[0].Equal(today) {
		t.Fatalf("days written = %v, want one for %v", repo.days, today)
	}
}

func TestSignOutBrowsersKeepsTheAskingOne(t *testing.T) {
	repo := &browsersFakeRepo{found: true}
	service := NewService(nil, Stores{Browsers: repo}, ports.NewFakeClock(time.Now()))
	ctx := context.Background()

	if err := service.SignOutBrowser(ctx, 1, 7, "this-browser"); err != nil {
		t.Fatal(err)
	}
	if repo.keptHash != shared.SHA256Hex("this-browser") {
		t.Fatal("the asking browser must be excluded from the deletion")
	}
	if count, err := service.SignOutOtherBrowsers(ctx, 1, "this-browser"); err != nil || count != 2 {
		t.Fatalf("sign out others = %d, %v", count, err)
	}
	repo.found = false
	if err := service.SignOutBrowser(ctx, 1, 8, "this-browser"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a number of someone else = %v, want not found", err)
	}
	repo.keptHash = ""
	if _, err := service.SignOutOtherBrowsers(ctx, 1, ""); !errors.Is(err, domain.ErrForbidden) || repo.keptHash != "" {
		t.Fatalf("without a browser cookie = %v, want forbidden and nothing deleted", err)
	}
}
