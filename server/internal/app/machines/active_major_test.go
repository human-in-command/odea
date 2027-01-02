package machines_test

import (
	"context"
	"errors"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type activeMajorTxKey struct{}

type fakeActiveMajorTx struct {
	calls int
}

func (tx *fakeActiveMajorTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	tx.calls++
	return fn(context.WithValue(ctx, activeMajorTxKey{}, true))
}

func (tx *fakeActiveMajorTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return tx.WithinTx(ctx, fn)
}

type fakeActiveMajorsStore struct {
	target          machinesports.ActiveMajorTarget
	targetErr       error
	recordedConfirm bool
	recordedMajor   string
	recordedBy      string
	getCalls        int
	setCalls        int
	getInTx         bool
	setInTx         bool
}

func (f *fakeActiveMajorsStore) GetActiveMajorTarget(ctx context.Context, _, _ int64, _ string) (machinesports.ActiveMajorTarget, error) {
	f.getCalls++
	f.getInTx, _ = ctx.Value(activeMajorTxKey{}).(bool)
	return f.target, f.targetErr
}

func (f *fakeActiveMajorsStore) SetInstallationActiveMajor(
	ctx context.Context,
	_ int64,
	_ int64,
	_ string,
	chosen domain.InstalledToolMajor,
	selectedBy string,
	_ time.Time,
	recordConfirmation bool,
) error {
	f.setCalls++
	f.setInTx, _ = ctx.Value(activeMajorTxKey{}).(bool)
	f.recordedMajor = chosen.Major
	f.recordedBy = selectedBy
	f.recordedConfirm = recordConfirmation
	return nil
}

func TestSetActiveMajor(t *testing.T) {
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	baseTarget := machinesports.ActiveMajorTarget{
		MachineID: 10,
		Machine:   "workbox",
		Installation: domain.Installation{
			ID:           42,
			MachineID:    10,
			MachineName:  "workbox",
			Tool:         "tool-a",
			Version:      "1.19.6",
			VersionMajor: "1",
			InstalledMajors: []domain.InstalledToolMajor{
				{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
				{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
			},
		},
	}

	t.Run("rejects non-operator actor with 403", func(t *testing.T) {
		store := &fakeActiveMajorsStore{target: baseTarget}
		txMgr := &fakeActiveMajorTx{}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store, Tx: txMgr})
		_, err := svc.SetActiveMajor(context.Background(), domain.Actor{Kind: domain.ActorSession, SessionID: 1}, 10, "tool-a", "2", false, now)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotOperator || store.setCalls != 0 || txMgr.calls != 0 {
			t.Fatalf("got err=%v setCalls=%d txCalls=%d, want not_operator", err, store.setCalls, txMgr.calls)
		}
	})

	t.Run("fails cleanly when transaction manager is not configured", func(t *testing.T) {
		store := &fakeActiveMajorsStore{target: baseTarget}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store})
		_, err := svc.SetActiveMajor(context.Background(), alice, 10, "tool-a", "2", true, now)
		if err == nil || store.getCalls != 0 || store.setCalls != 0 {
			t.Fatalf("expected error without tx manager, got err=%v getCalls=%d setCalls=%d", err, store.getCalls, store.setCalls)
		}
	})

	t.Run("returns 404 when machine not owned or missing", func(t *testing.T) {
		store := &fakeActiveMajorsStore{targetErr: domain.ErrNotFound}
		txMgr := &fakeActiveMajorTx{}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store, Tx: txMgr})
		_, err := svc.SetActiveMajor(context.Background(), alice, 99, "tool-a", "2", false, now)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("got err=%v, want not_found", err)
		}
	})

	t.Run("returns 404 when tool is not installed", func(t *testing.T) {
		store := &fakeActiveMajorsStore{target: machinesports.ActiveMajorTarget{MachineID: 10, Machine: "workbox"}}
		txMgr := &fakeActiveMajorTx{}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store, Tx: txMgr})
		_, err := svc.SetActiveMajor(context.Background(), alice, 10, "missing", "2", false, now)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("got err=%v, want not_found", err)
		}
	})

	t.Run("refuses unconfirmed untested major with 409 untested_major_version", func(t *testing.T) {
		store := &fakeActiveMajorsStore{target: baseTarget}
		txMgr := &fakeActiveMajorTx{}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store, Tx: txMgr})
		_, err := svc.SetActiveMajor(context.Background(), alice, 10, "tool-a", "2", false, now)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion || store.setCalls != 0 {
			t.Fatalf("got err=%v setCalls=%d, want 409 untested_major_version", err, store.setCalls)
		}
	})

	t.Run("confirms and switches to untested major inside one transaction", func(t *testing.T) {
		store := &fakeActiveMajorsStore{target: baseTarget}
		txMgr := &fakeActiveMajorTx{}
		svc := machinesapp.NewService(machinesapp.Stores{ActiveMajors: store, Tx: txMgr})
		res, err := svc.SetActiveMajor(context.Background(), alice, 10, "tool-a", "2", true, now)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.ActiveMajor != "2" || res.SelectedMajorBy != alice.Handle() || !res.SelectedMajorAt.Equal(now) {
			t.Fatalf("unexpected result: %+v", res)
		}
		if txMgr.calls != 1 || !store.getInTx || !store.setInTx {
			t.Fatalf("expected read+write inside one tx: txCalls=%d getInTx=%v setInTx=%v", txMgr.calls, store.getInTx, store.setInTx)
		}
		if store.setCalls != 1 || !store.recordedConfirm || store.recordedMajor != "2" || store.recordedBy != alice.Handle() {
			t.Fatalf("unexpected store calls: %+v", store)
		}
	})
}
