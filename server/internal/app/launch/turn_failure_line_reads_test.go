package launch

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// #2157: a failed account read for a refusal text must not abort the retry launch.

var errTxAborted = errors.New("current transaction is aborted")

type txLevelKey struct{}

type txLevel struct{ aborted bool }

type abortingTx struct{ ports.TxManager }

func (m abortingTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	level := &txLevel{}
	return m.TxManager.WithinTx(context.WithValue(ctx, txLevelKey{}, level), func(txCtx context.Context) error {
		if err := fn(txCtx); err != nil {
			return err
		}
		if level.aborted {
			return errTxAborted
		}
		return nil
	})
}

func failedStatement(ctx context.Context) error {
	if level, ok := ctx.Value(txLevelKey{}).(*txLevel); ok {
		level.aborted = true
	}
	return errStoreDown
}

// refusalTextAccounts fails the read of the owner's accounts made to word the
// refusal, and only that one.
type refusalTextAccounts struct {
	sharedToolAccountRepository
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
			return r.sharedToolAccountRepository.ListToolAccountsByOwner(ctx, ownerID)
		}
	}
}

func TestChainRetrySurvivesAFailedReadForTheRefusalText(t *testing.T) {
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	params := `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"provider":"anthropic","account_label":"from the parameters","level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea"}`
	svc, repo, _ := chainEnv(t, params)
	accounts := &refusalTextAccounts{sharedToolAccountRepository: svc.stores.ToolAccounts.(sharedToolAccountRepository)}
	svc.stores.ToolAccounts = accounts
	accountStores := turnFailureAccountStores(repo)
	accountStores.ToolAccounts = accounts
	setTestAccountStores(svc, accountStores)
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
