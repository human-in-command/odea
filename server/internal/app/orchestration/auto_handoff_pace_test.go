package orchestration

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
)

func TestAutoHandoffOwnerPaceIsCountedPerOwner(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

	s.recordAutoHandoffOwnerTrigger(ctx, 1, now)

	if !s.isAutoHandoffOwnerRateLimited(ctx, 1, now.Add(10*time.Second)) {
		t.Fatal("owner 1 started a handoff 10 seconds ago: the pace must hold")
	}
	if s.isAutoHandoffOwnerRateLimited(ctx, 2, now.Add(10*time.Second)) {
		t.Fatal("owner 2 had no handoff: owner 1's pace must not delay owner 2")
	}
	if s.isAutoHandoffOwnerRateLimited(ctx, 1, now.Add(domain.AutoHandoffPaceInterval)) {
		t.Fatal("owner 1's pace must be over after one interval")
	}
}

func TestAutoHandoffBlockedLogsTheOwnerPaceWait(t *testing.T) {
	var logs bytes.Buffer
	s := &Service{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * time.Second)
	it := runtimeapp.ConnectorSessionMetricInput{SessionID: 42}

	waiting := domain.AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 7, LastOwnerAutoAt: &recent}
	if !s.autoHandoffBlocked(ctx, it, waiting, now) {
		t.Fatal("an owner whose pace holds must not get an automatic handoff")
	}
	if !strings.Contains(logs.String(), "waits for the owner's pace") || !strings.Contains(logs.String(), "owner_user_id=7") {
		t.Fatalf("the wait must be visible in the log, got %q", logs.String())
	}

	logs.Reset()
	free := domain.AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 8}
	if s.autoHandoffBlocked(ctx, it, free, now) {
		t.Fatal("an owner with no recent automatic handoff must proceed")
	}
	if logs.Len() != 0 {
		t.Fatalf("no wait, no log, got %q", logs.String())
	}
}
