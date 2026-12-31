package launch

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

const (
	refusalAccountA = int64(10)
	refusalAccountB = int64(11)
)

// refusalRepo keeps windows and capabilities as the database does: one window per
// account, scope and name, one document per account key.
type refusalRepo struct{ *lot1aOrchRepo }

// noAccountMerge finds no default account to fold.
type noAccountMerge struct {
	toolaccountsports.AccountMergeRepository
}

func (noAccountMerge) ListAccountMergeFacts(context.Context, int64, string) ([]domain.AccountMergeFacts, error) {
	return nil, nil
}

func (r *refusalRepo) UpsertQuota(_ context.Context, _ int64, w domain.QuotaWindow) (domain.QuotaWindow, error) {
	for i, q := range r.quotas {
		if q.ToolAccountID == w.ToolAccountID && q.Scope == w.Scope && q.WindowName == w.WindowName {
			r.quotas[i] = w
			return w, nil
		}
	}
	r.quotas = append(r.quotas, w)
	return w, nil
}

func (r *refusalRepo) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	for i := range r.toolAccounts {
		if r.toolAccounts[i].Key == acc.Key {
			if acc.Capabilities != nil {
				r.toolAccounts[i].Capabilities = acc.Capabilities
			}
			return r.toolAccounts[i], nil
		}
	}
	return acc, nil
}

func (r *refusalRepo) UpsertInventoryChoice(_ context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error) {
	return c, nil
}

func (r *refusalRepo) account(id int64) domain.ToolAccount {
	for _, acc := range r.toolAccounts {
		if acc.ID == id {
			return acc
		}
	}
	return domain.ToolAccount{}
}

// blocked reads the two accounts as the failover, the delivery and the launch do.
func (r *refusalRepo) blocked(now time.Time) map[int64]bool {
	windows := append(append([]domain.QuotaWindow{}, r.quotas...), domain.BackoffQuotaWindows(r.toolAccounts, now)...)
	board := domain.NewCreditBoard(r.toolAccounts, windows, nil, now)
	out := map[int64]bool{}
	for _, id := range []int64{refusalAccountA, refusalAccountB} {
		sess := domain.CreditSession{ToolAccountID: &id, MachineID: 10, Tool: "opencode"}
		out[id] = board.DeliveryCreditOf(sess, nil, r.toolAccounts, now).Exhausted != nil
	}
	return out
}

type refusalMachine string

const (
	oneToolTwoAccounts  refusalMachine = "two accounts on one tool"
	twoToolsTwoAccounts refusalMachine = "two tools on two accounts"
	oneToolOneAccount   refusalMachine = "one tool on one of the accounts"
)

func refusalEnv(machine refusalMachine, tier domain.BillingTier) (*Service, *refusalRepo) {
	a, b := refusalAccountA, refusalAccountB
	base := &lot1aOrchRepo{toolAccounts: []domain.ToolAccount{
		{ID: a, OwnerUserID: 1, Provider: "openrouter", Key: "openrouter:a", BillingTier: tier},
		{ID: b, OwnerUserID: 1, Provider: "openrouter", Key: "openrouter:b", BillingTier: tier},
	}}
	toolOfB := "opencode"
	switch machine {
	case oneToolTwoAccounts:
		base.installations = []domain.Installation{{ID: 1, MachineID: 10, Tool: "opencode", ToolAccountID: &a,
			Accounts: []domain.InstallationAccount{{InstallationID: 1, ToolAccountID: a}, {InstallationID: 1, ToolAccountID: b}}}}
	case twoToolsTwoAccounts:
		toolOfB = "pi"
		base.installations = []domain.Installation{
			{ID: 1, MachineID: 10, Tool: "opencode", ToolAccountID: &a},
			{ID: 2, MachineID: 10, Tool: "pi", ToolAccountID: &b},
		}
	case oneToolOneAccount:
		base.installations = []domain.Installation{{ID: 1, MachineID: 10, Tool: "opencode", ToolAccountID: &b}}
	}
	repo := &refusalRepo{base}
	stores := lot1aStores(base)
	stores.ToolAccounts, stores.Installations, stores.Quotas = repo, repo, repo
	stores.ToolConnections, stores.ConnectorConfig, stores.SpawnActions = repo, repo, repo
	accountStores := lot1aAccountStores(base)
	accountStores.ToolAccounts, accountStores.Installations, accountStores.Quotas = repo, repo, repo
	accountStores.ToolConnections, accountStores.ConnectorConfig = repo, repo
	accountStores.AccountMerge = noAccountMerge{}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		601: {Session: domain.Session{ID: 601, Adapter: toolOfB, ToolAccountID: &b}, MachineID: 10, OwnerUserID: 1},
	}}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	return newTestService(stubTxManager{}, stores, accountStores, nil, sessions, nil, nil, &stubClock{now: now}), repo
}

// A refusal that does not say its account counts for every account it may be about:
// neither is healthy enough to receive the sessions of the other.
func TestRefusalWithoutAccountCountsForEveryPossibleOne(t *testing.T) {
	ofB := int64(601)
	for _, tc := range []struct {
		machine refusalMachine
		session *int64
		want    map[int64]bool
	}{
		{machine: oneToolTwoAccounts, want: map[int64]bool{refusalAccountA: true, refusalAccountB: true}},
		{machine: twoToolsTwoAccounts, want: map[int64]bool{refusalAccountA: true, refusalAccountB: true}},
		{machine: oneToolOneAccount, want: map[int64]bool{refusalAccountB: true}},
		{machine: oneToolTwoAccounts, session: &ofB, want: map[int64]bool{refusalAccountB: true}},
		{machine: twoToolsTwoAccounts, session: &ofB, want: map[int64]bool{refusalAccountB: true}},
	} {
		for _, tier := range []domain.BillingTier{domain.BillingTierPaid, domain.BillingTierFree} {
			name := machineCase(tc.machine, tc.session) + ", " + string(tier)
			t.Run(name, func(t *testing.T) {
				svc, repo := refusalEnv(tc.machine, tier)
				now := svc.clock.Now()
				if err := report(t, svc, OutOfCreditInput{Provider: "openrouter", Window: "5h", SessionID: tc.session, Detail: "usage limit reached"}); err != nil {
					t.Fatal(err)
				}
				got := repo.blocked(now.Add(time.Minute))
				for _, id := range []int64{refusalAccountA, refusalAccountB} {
					if got[id] != tc.want[id] {
						t.Errorf("account %d blocked = %v, want %v", id, got[id], tc.want[id])
					}
					paused := domain.ActiveAccountBackoff(repo.account(id).Capabilities, nil, now.Add(time.Minute)) != nil
					if want := tc.want[id] && tier == domain.BillingTierFree; paused != want {
						t.Errorf("account %d paused = %v, want %v", id, paused, want)
					}
				}
				// The refusal ends at its reset, even if no reading ever comes.
				var reset time.Time
				for _, w := range append(append([]domain.QuotaWindow{}, repo.quotas...), domain.BackoffQuotaWindows(repo.toolAccounts, now)...) {
					if w.ResetsAt.After(reset) {
						reset = *w.ResetsAt
					}
				}
				if !domain.CreditResetDueForWake(repo.quotas[0], repo.quotas[0].ResetsAt.Add(time.Minute)) {
					t.Error("the reset of the refusal must wake its sessions")
				}
				if after := repo.blocked(reset.Add(time.Second)); after[refusalAccountA] || after[refusalAccountB] {
					t.Errorf("still blocked after the reset: %v", after)
				}
			})
		}
	}
}

func machineCase(machine refusalMachine, session *int64) string {
	if session != nil {
		return string(machine) + ", known session"
	}
	return string(machine)
}
