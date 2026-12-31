package auth

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type accountStatesFake struct {
	accounts  []domain.AccountStanding
	states    map[int64]domain.OrgAccountState
	signedOut []int64
	recorded  []domain.AccountStanding
}

func (f *accountStatesFake) LockAccountStandings(context.Context, int64) ([]domain.AccountStanding, error) {
	return f.accounts, nil
}

func (f *accountStatesFake) SetAccountState(_ context.Context, userID int64, state domain.OrgAccountState) error {
	f.states[userID] = state
	return nil
}

func (f *accountStatesFake) WithdrawAdministratorRight(context.Context, int64) error {
	return nil
}

func (f *accountStatesFake) DeleteAllUISessions(_ context.Context, userID int64) error {
	f.signedOut = append(f.signedOut, userID)
	return nil
}

func (f *accountStatesFake) RecordAccountStateChange(_ context.Context, _ int64, account domain.AccountStanding, _ time.Time) error {
	f.recorded = append(f.recorded, account)
	return nil
}

func TestSetAccountStateSignsOutOnlyOnSuspension(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		from, to            domain.OrgAccountState
		signedOut, recorded int
	}{
		"suspend":    {domain.OrgAccountStateActive, domain.OrgAccountStateSuspended, 1, 1},
		"reactivate": {domain.OrgAccountStateSuspended, domain.OrgAccountStateActive, 0, 1},
		"no change":  {domain.OrgAccountStateSuspended, domain.OrgAccountStateSuspended, 0, 0},
	} {
		fake := &accountStatesFake{
			accounts: []domain.AccountStanding{{UserID: 7, Login: "member", State: tc.from}},
			states:   map[int64]domain.OrgAccountState{},
		}
		service := NewService(passkeyFakeTx{}, Stores{AccountStates: fake}, passkeyFakeClock{})
		account, err := service.SetAccountState(context.Background(), domain.AccountStateRequest{
			ActorUserID: 1, TargetUserID: 7, Next: tc.to, Confirmed: true,
		})
		if err != nil || account.State != tc.to {
			t.Fatalf("%s: account = %+v, error = %v", name, account, err)
		}
		if len(fake.signedOut) != tc.signedOut || len(fake.recorded) != tc.recorded {
			t.Errorf("%s: signed out %v, recorded %v", name, fake.signedOut, fake.recorded)
		}
	}
}
