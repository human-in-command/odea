package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

// The golden bytes of the launch a credit switch writes (#1785). The
// instruction is a long text of its own, compared apart.
func TestCreditSwitchParamsGolden(t *testing.T) {
	svc := newTestService(stubTxManager{}, Stores{}, nil, nil, nil, nil, Config{})
	origin := int64(101)
	full := creditBlockedSession{provider: "anthropic", cause: domain.UnavailableCauseExhausted,
		sess: workerports.CreditSession{SessionID: 601, MachineID: 10, Role: "dev", Reasoning: "high", CWD: " /srv/odea ", LaunchOriginThreadID: &origin}}
	bare := creditBlockedSession{sess: workerports.CreditSession{SessionID: 601, Repo: "odea"}}
	inRepo := creditBlockedSession{sess: workerports.CreditSession{SessionID: 601, Repo: "odea", CWD: "/srv/odea/.local/wt"}}
	for _, c := range []struct {
		name, want string
		in         creditBlockedSession
		target     domain.AvailableModel
	}{
		{"full", `{"credit_switch":true,"folder":"/srv/odea","from_provider":"anthropic","instruction":"…","machine_id":10,"model":"claude-sonnet-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"reasoning":"medium","rescue":true,"role":"dev","thread_id":101,"tool":"claude-code","unavailable_cause":"exhausted"}`, full, domain.AvailableModel{ID: "claude-sonnet-5-5", Effort: "medium"}},
		{"empty values stay written", `{"credit_switch":true,"from_provider":"","instruction":"…","machine_id":0,"model":"","name":"claude-code","predecessor_id":601,"predecessor_session_id":601,"repository":"odea","rescue":true,"role":"","tool":"claude-code","unavailable_cause":""}`, bare, domain.AvailableModel{}},
		{"folder and repository both travel", `{"credit_switch":true,"folder":"/srv/odea/.local/wt","from_provider":"","instruction":"…","machine_id":0,"model":"","name":"claude-code","predecessor_id":601,"predecessor_session_id":601,"repository":"odea","rescue":true,"role":"","tool":"claude-code","unavailable_cause":""}`, inRepo, domain.AvailableModel{}},
	} {
		params, _ := svc.buildCreditSwitchParams(context.Background(), c.in, &domain.Installation{Tool: "claude-code"}, c.target, time.Unix(0, 0).UTC())
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Instruction string `json:"instruction"`
		}
		if err := json.Unmarshal(raw, &p); err != nil || p.Instruction == "" {
			t.Fatalf("no instruction in %s", raw)
		}
		encoded, _ := json.Marshal(p.Instruction)
		if got := strings.Replace(string(raw), string(encoded), `"…"`, 1); got != c.want {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}
