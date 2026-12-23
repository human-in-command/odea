package orchestration

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// #2157: a failed account read for a refusal text must not abort the retry launch.

// refusalTextAccounts fails the read of the owner's accounts made to word the
// refusal, and only that one.
type refusalTextAccounts struct {
	orchestrationports.ToolAccountRepository
	failed int
}

func (r *refusalTextAccounts) ListToolAccountsByOwner(ctx context.Context, ownerID int64) ([]domain.ToolAccount, error) {
	pcs := make([]uintptr, 8)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		frame, more := frames.Next()
		if strings.Contains(frame.Function, ".refusedSubscription") {
			r.failed++
			return nil, failedStatement(ctx)
		}
		if !more {
			return r.ToolAccountRepository.ListToolAccountsByOwner(ctx, ownerID)
		}
	}
}

func TestChainRetrySurvivesAFailedReadForTheRefusalText(t *testing.T) {
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	params := `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"provider":"anthropic","account_label":"from the parameters","level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea"}`
	svc, repo, _ := chainEnv(t, params)
	accounts := &refusalTextAccounts{ToolAccountRepository: svc.stores.ToolAccounts}
	svc.stores.ToolAccounts = accounts
	svc.tx = abortingTx{TxManager: svc.tx}
	in := TurnFailureInput{SessionKey: "key", Cause: "quota exhausted", Kind: "quota", FirstTurn: true}
	if _, err := svc.ReportTurnFailure(context.Background(), conn, in); err != nil {
		t.Fatalf("ReportTurnFailure: %v", err)
	}
	if accounts.failed != 1 {
		t.Fatalf("failed reads = %d, want the one for the refusal text", accounts.failed)
	}

	var next *domain.Action
	for i, a := range repo.createdActions {
		if a.Type == domain.ActionTypeSessionSpawn {
			next = &repo.createdActions[i]
		}
	}
	if next == nil {
		t.Fatalf("no retry launch: %+v", repo.createdActions)
	}
	refusals := domain.RefusalsOfParams(next.Parameters)
	if len(refusals) != 1 || refusals[0].Provider != "anthropic" || refusals[0].Label != "from the parameters" {
		t.Fatalf("refusals = %+v, want the subscription named by the parameters", refusals)
	}
}
