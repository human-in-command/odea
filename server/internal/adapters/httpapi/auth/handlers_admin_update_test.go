package auth

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestAdminConsoleUpdate(t *testing.T) {
	at := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	answer := func(status domain.UpdateStatus, err error) adminConsoleUpdateJSON {
		h := &handler{deps: Deps{Logger: slog.New(slog.DiscardHandler), UpdateStatus: func(context.Context) (domain.UpdateStatus, error) {
			return status, err
		}}}
		return h.adminConsoleUpdate(context.Background())
	}

	got := answer(domain.UpdateStatus{State: domain.UpdateCheckAvailable, CheckedAt: at,
		Release: &domain.PublishedRelease{Version: "1.4.0", PublishedAt: at, NotesURL: "https://example.test/n"}}, nil)
	if got.State != domain.UpdateCheckAvailable || got.CheckedAt == nil || got.FailingSince != nil ||
		got.Release == nil || got.Release.PublishedAt != "2027-03-10T12:00:00Z" {
		t.Fatalf("available: %+v", got)
	}
	got = answer(domain.UpdateStatus{State: domain.UpdateCheckUnavailable}, errors.New("down"))
	if got.State != domain.UpdateCheckUnavailable || got.CheckedAt != nil || got.Release != nil {
		t.Fatalf("unreadable: %+v", got)
	}
	if got := (&handler{}).adminConsoleUpdate(context.Background()); got.State != domain.UpdateCheckDisabled {
		t.Fatalf("unwired: %+v", got)
	}
}
