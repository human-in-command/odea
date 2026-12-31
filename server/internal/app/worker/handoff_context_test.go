package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type failingRescueRepo struct{ failoverStubWorkerRepo }

func (r *failingRescueRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, errors.New("boom")
}

func (r *failingRescueRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return nil, 0, errors.New("boom")
}

func (r *failingRescueRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", errors.New("boom")
}

func (r *failingRescueRepo) ResolveHandoffLastKnownNote(context.Context, int64) (string, time.Time, error) {
	return "stale", time.Now(), errors.New("boom")
}

func (r *failingRescueRepo) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return true, nil
}

func TestRescueBriefNamesWhatCouldNotBeReadAndWarnsInATeam(t *testing.T) {
	t.Parallel()
	repo := &failingRescueRepo{}
	stores := repo.stores()
	stores.CreditHandoffCtx = repo
	svc := newTestService(failoverStubTx{}, stores, nil, nil, &failoverStubClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultConfig())

	got := svc.buildRescueHandoffInstruction(context.Background(),
		workerports.CreditSession{SessionID: 1, AgentName: "dev", MachineName: "box", Code: "ab12", Role: "Developer", LaunchBrief: "Fix the list."},
		domain.UnavailableCauseExhausted, "claude-code", "", "", time.Time{})

	if !strings.HasPrefix(got, domain.TeamSessionNotice+"\n\n") {
		t.Errorf("no team notice:\n%s", got)
	}
	for _, want := range []string{
		"threads at handoff could not be read", "started by dev@box#ab12 \"Developer\" with `odea pulse`",
		"## Original role and brief\nThey could not be read", "Developer", "Fix the list.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "## Last known handoff note") {
		t.Errorf("a failed read must add no note:\n%s", got)
	}
}

func TestRescueBriefCarriesTheDatedLineageNote(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		note          string
		want, without string
	}{
		"known note": {"Phase 2: migrate the queue.", "recorded 2026-12-30 08:25 UTC", "## Original brief"},
		"no note":    {"", "## Original brief from the initial launch (historical — may be superseded)\nPhase 1: onboarding.", "## Last known handoff note"},
	} {
		repo := &failoverStubRescueRepo{originalBrief: "Phase 1: onboarding.", lastNote: c.note}
		if c.note != "" {
			repo.lastNoteAt = time.Date(2026, 12, 30, 8, 25, 0, 0, time.UTC)
		}
		svc := newTestService(failoverStubTx{}, repo.stores(), nil, nil, &failoverStubClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultConfig())

		got := svc.buildRescueHandoffInstruction(context.Background(),
			workerports.CreditSession{SessionID: 1, AgentName: "dev", MachineName: "box", Code: "ab12"},
			domain.UnavailableCauseExhausted, "claude-code", "", "", time.Time{})

		if !strings.Contains(got, c.want) || !strings.Contains(got, c.note) || strings.Contains(got, c.without) {
			t.Errorf("%s: unexpected brief:\n%s", name, got)
		}
	}
}
