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

// failingRescueRepo fails the reads of a rescue brief.
type failingRescueRepo struct{ failoverStubWorkerRepo }

func (r *failingRescueRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, errors.New("boom")
}

func (r *failingRescueRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, error) {
	return nil, errors.New("boom")
}

func (r *failingRescueRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", errors.New("boom")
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
		"threads at handoff could not be read", "started by dev@box#ab12 with `odea pulse`",
		"## Original role and brief\nThey could not be read", "Developer", "Fix the list.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
