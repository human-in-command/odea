package toolaccounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type declareTx struct{ committed bool }

func (tx *declareTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	err := fn(ctx)
	tx.committed = err == nil
	return err
}

func (tx *declareTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return tx.WithinTx(ctx, fn)
}

type declaredInstallations struct {
	toolaccountsports.InstallationRepository
}

func (declaredInstallations) UpsertInstallation(_ context.Context, inst domain.Installation) (domain.Installation, error) {
	inst.ID = 1
	return inst, nil
}

type declaredAccounts struct {
	toolaccountsports.InstallationAccountsRepository
}

func (declaredAccounts) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

type refusingRouting struct {
	stubRoutingRepo
	err error
}

func (r *refusingRouting) UpdateMachineDeclaration(context.Context, int64, []byte, []byte) error {
	return r.err
}

func TestDeclareInstallationsFailsWithTheMachineDeclaration(t *testing.T) {
	t.Parallel()
	failure := errors.New("machine write failed")
	tx := &declareTx{}
	svc := NewService(tx, Stores{Installations: declaredInstallations{}, InstallAccounts: declaredAccounts{}, Routing: &refusingRouting{err: failure}},
		nil, nil, nil, &stubClock{now: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)})

	saved, err := svc.DeclareInstallations(context.Background(), domain.Actor{Kind: domain.ActorMachine, MachineID: 4},
		[]InstallationItemInput{{Tool: "custom-tool"}}, &MachineDeclaration{Capabilities: []byte(`{}`)})

	if !errors.Is(err, failure) {
		t.Fatalf("DeclareInstallations error = %v, want %v", err, failure)
	}
	if tx.committed || saved != nil {
		t.Fatalf("committed=%v saved=%v, want nothing kept", tx.committed, saved)
	}
}

type stubRoutingRepo struct {
	gotOwner int64
}
