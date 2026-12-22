package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// A session lost to an exhausted subscription is moved at the level of its launch while
// it runs the model of that launch, and the replacement carries that level on; with
// another model, or no level, the level follows the model as before.
func TestCreditFailoverKeepsTheLaunchLevel(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// The session's own model decides the level of the successor when no launch
	// level is kept. Opus is expert at every effort, Sonnet is advanced, so the
	// advanced rows run the session on Sonnet and the expert row on Opus.
	for _, tc := range []struct {
		name, launch, sessModel, wantLevel string
		wantRank                           int
	}{
		{"launched at expert, still on that model", `{"model":"claude-opus-5-5","level":"expert"}`, "claude-opus-5-5", "expert", domain.ExpertRank},
		{"model changed since the launch", `{"model":"claude-opus-5-5","level":"expert"}`, "claude-sonnet-5-5", "", domain.AdvancedRank},
		{"launched at max, never taken back", `{"model":"claude-opus-5-5","level":"max"}`, "claude-sonnet-5-5", "", domain.AdvancedRank},
		{"launched without a model", `{"level":"expert"}`, "claude-sonnet-5-5", "", domain.AdvancedRank},
		{"launched without a level", `{"model":"claude-opus-5-5"}`, "claude-sonnet-5-5", "", domain.AdvancedRank},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, eph := failoverScenario(now)
			repo.creditSess[1][0].LaunchParams = []byte(tc.launch)
			repo.creditSess[1][0].Model = tc.sessModel
			svc := newTestService(failoverStubTx{}, repo.stores(), nil, eph, &failoverStubClock{now: now}, logger, DefaultConfig())
			if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
				t.Fatalf("RunCreditFailoverTick: %v", err)
			}
			if len(repo.actions) != 1 {
				t.Fatalf("actions = %d, want the relay", len(repo.actions))
			}
			var params map[string]any
			if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
				t.Fatalf("unmarshal params: %v", err)
			}
			level, _ := params["level"].(string)
			model, _ := params["model"].(string)
			if level != tc.wantLevel {
				t.Errorf("level carried on = %q, want %q", level, tc.wantLevel)
			}
			if got := domain.ModelRank("gemini", model); got != tc.wantRank {
				t.Errorf("model %q is of rank %d, want %d", model, got, tc.wantRank)
			}
		})
	}
}
