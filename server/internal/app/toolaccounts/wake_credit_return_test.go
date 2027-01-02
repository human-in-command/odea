package toolaccounts

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type recordingWakeRetrier struct {
	ownerIDs []int64
}

func (r *recordingWakeRetrier) RetryWaitingHibernatedHandoffsForOwner(_ context.Context, ownerUserID int64) (int, error) {
	r.ownerIDs = append(r.ownerIDs, ownerUserID)
	return 1, nil
}

type wakeCreditReturnRepo struct {
	*lot1aOrchRepo
	accountID int64
}

func (r *wakeCreditReturnRepo) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	if acc.ID == 0 {
		acc.ID = r.accountID
	}
	return acc, nil
}

func (r *wakeCreditReturnRepo) UpsertQuota(_ context.Context, _ int64, window domain.QuotaWindow) (domain.QuotaWindow, error) {
	return window, nil
}

func TestPutConnectorToolAccounts_TriggersWaitingWakeRetryWhenCreditReturns(t *testing.T) {
	env := newLiveSessionEnv()
	full, low := 100.0, 10.0
	resets := env.now.Add(2 * time.Hour)
	env.repo.toolAccounts = []domain.ToolAccount{
		{ID: 10, OwnerUserID: 1, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, Key: "anthropic:default"},
	}
	env.repo.quotas = []domain.QuotaWindow{
		{ToolAccountID: 10, WindowName: "5h", Scope: "", Utilization: &full, MeasuredAt: env.now.Add(-10 * time.Minute), ResetsAt: &resets},
	}
	env.repo.choices = []domain.InventoryChoice{{MachineID: 10, Kind: "tool_account", Key: "anthropic:default"}}
	stub := &wakeCreditReturnRepo{lot1aOrchRepo: env.repo, accountID: 10}
	env.svc.stores.ToolAccounts = stub
	env.svc.stores.Quotas = stub

	retrier := &recordingWakeRetrier{}
	env.svc.SetHibernatedWakeRetrier(retrier)

	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	_, err := env.svc.PutConnectorToolAccounts(env.ctx, actor, []ConnectorToolAccountInput{{
		Provider:   "anthropic",
		Label:      "Claude",
		Type:       domain.AccountTypeSubscription,
		Identifier: "anthropic:default",
		Quotas:     []ConnectorToolAccountQuotaInput{{Window: "5h", Utilization: &low, ResetsAt: &resets}},
	}})
	if err != nil {
		t.Fatalf("PutConnectorToolAccounts: %v", err)
	}
	if len(retrier.ownerIDs) != 1 || retrier.ownerIDs[0] != 1 {
		t.Fatalf("RetryWaitingHibernatedHandoffsForOwner calls = %v, want [1]", retrier.ownerIDs)
	}
}
