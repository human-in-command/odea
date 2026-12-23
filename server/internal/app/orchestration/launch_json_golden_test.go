package orchestration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type goldenLevels struct {
	orchestrationports.OrchestrationLevelRepository
	snapshot []byte
}

func (g *goldenLevels) RecordArbitrationDecision(_ context.Context, e domain.ArbitrationAuditEntry) error {
	g.snapshot = e.QuotaSnapshot
	return nil
}

type goldenSpawnFailure struct {
	*turnFailureRepo
	result []byte
}

func (g *goldenSpawnFailure) FailSpawnAction(_ context.Context, _ int64, result []byte, _ time.Time) (bool, error) {
	g.result = result
	return true, nil
}

func goldenDetails(t *testing.T, name string, ref *domain.Refusal, want string) {
	t.Helper()
	raw, err := json.Marshal(ref.ToResponse().Details)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if string(raw) != want {
		t.Errorf("%s: details = %s, want %s", name, raw, want)
	}
}

// The bytes written by the launch code before its values got types (#1790).
func TestGoldenLaunchRefusalDetailsOfTheService(t *testing.T) {
	agent := domain.Actor{Kind: domain.ActorSession}
	goldenDetails(t, "kept out", ownerKeptOutRefusal(agent, "host", domain.Installation{Tool: "claude-code"}, "detected"),
		`{"machine":"host","reason_code":"tool_to_confirm","tool":"claude-code"}`)
	goldenDetails(t, "excluded, empty values", ownerKeptOutRefusal(agent, "", domain.Installation{}, "excluded"),
		`{"machine":"","reason_code":"tool_excluded","tool":""}`)

	insts := []domain.Installation{{ID: 1, MachineID: 10, Tool: "claude-code",
		Capabilities: []byte(`{"repositories":[{"name":"app","path":"/home/dev/app","to_approve":true},{"path":"/home/dev/bare","to_approve":true}]}`)}}
	goldenDetails(t, "repository", checkRepositoryApproval(agent, 10, "host", "claude-code", "app", "", insts, nil),
		`{"key":"/home/dev/app","machine":"host","machine_id":10,"path":"/home/dev/app","repository":"app","tool":"claude-code"}`)
	goldenDetails(t, "repository, empty values", checkRepositoryApproval(domain.Actor{}, 0, "", "", "", "/home/dev/bare", insts, nil),
		`{"key":"/home/dev/bare","machine":"","machine_id":0,"path":"/home/dev/bare","repository":"","tool":""}`)
}

func TestGoldenArbitrationSnapshot(t *testing.T) {
	filling, pace := 0.5, 1.25
	for name, c := range map[string]struct {
		choice domain.ArbitrationChoice
		want   string
	}{
		"measured": {
			domain.ArbitrationChoice{Filling: &filling, Pace: &pace, Model: domain.AvailableModel{Account: "anthropic", Rank: 2, Effort: "high"}},
			`{"chosen_rank":2,"effort":"high","filling":0.5,"pace":1.25,"provider":"anthropic","rank":1,"zdr_required":true}`,
		},
		"unknown values": {
			domain.ArbitrationChoice{},
			`{"chosen_rank":0,"effort":"","filling":null,"pace":null,"provider":"","rank":1,"zdr_required":true}`,
		},
	} {
		levels := &goldenLevels{}
		s := &Service{stores: Stores{Levels: levels}}
		s.recordArbitration(context.Background(), 1, 1, &c.choice, "r", true, "")
		if string(levels.snapshot) != c.want {
			t.Errorf("%s: snapshot = %s, want %s", name, levels.snapshot, c.want)
		}
	}
}

func TestGoldenLaunchDriftDetails(t *testing.T) {
	d := launchDrift{sess: domain.SessionDetail{Session: domain.Session{ID: 5}}, act: domain.Action{ID: 7}}
	want := `{"action_id":7,"applied_effort":"","applied_model":"","effort_drift":false,"model_drift":false,"requested_effort":"","requested_model":"","session_id":5}`
	if got := string(d.details()); got != want {
		t.Errorf("details = %s, want %s", got, want)
	}
	d.level, d.reqModel, d.appliedModel = "expert", "a", "b"
	d.drift = domain.LaunchConfigDrift{RequestedEffort: "high", AppliedEffort: "low", ModelDrift: true, EffortDrift: true}
	want = `{"action_id":7,"applied_effort":"low","applied_model":"b","effort_drift":true,"model_drift":true,"requested_effort":"high","requested_level":"expert","requested_model":"a","session_id":5}`
	if got := string(d.details()); got != want {
		t.Errorf("details = %s, want %s", got, want)
	}
}

func TestGoldenFirstTurnFailureResult(t *testing.T) {
	for cause, want := range map[string]string{
		"boom": `{"detail":"boom","first_turn_failed":true}`,
		"":     `{"detail":"","first_turn_failed":true}`,
	} {
		store := &goldenSpawnFailure{}
		s := &Service{stores: Stores{SpawnActions: store}}
		act := domain.Action{ID: 7}
		if _, _, _, _, _, err := s.applySpawnFailureInTx(context.Background(), domain.Actor{}, domain.SessionDetail{}, false,
			&act, cause, apiv3.TurnFailureKind(""), false, time.Time{}); err != nil {
			t.Fatal(err)
		}
		if string(store.result) != want {
			t.Errorf("result = %s, want %s", store.result, want)
		}
	}
}
