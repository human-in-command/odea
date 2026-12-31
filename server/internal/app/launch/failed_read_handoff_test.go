package launch

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

// A retry chain does not take a failed read for "no candidate".
func TestLaunchChainRetryStopsOnAFailedRead(t *testing.T) {
	params := `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea"}`
	svc, repo, _ := chainEnv(t, params)
	reads := &failingReads{lot1aOrchRepo: &repo.lot1aOrchRepo, fail: "quotas"}
	stores := svc.stores
	stores.Quotas = reads
	svc.stores = stores
	accountStores := turnFailureAccountStores(repo)
	accountStores.Quotas = reads
	setTestAccountStores(svc, accountStores)
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	_, err := svc.ReportTurnFailure(context.Background(), conn, TurnFailureInput{SessionKey: "key", Cause: "quota exhausted", Kind: "quota", FirstTurn: true})
	assertUnavailable(t, err)
	if len(repo.createdActions) != 0 {
		t.Fatalf("retried despite the failed read: %+v", repo.createdActions)
	}
}
