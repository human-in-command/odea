package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type turnCutTxKey struct{}

type turnCutRollbackTx struct {
	rollbacks int
	commits   int
	onAbort   func()
}

func (m *turnCutRollbackTx) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	txCtx := context.WithValue(ctx, turnCutTxKey{}, true)
	if err := fn(txCtx); err != nil {
		m.rollbacks++
		if m.onAbort != nil {
			m.onAbort()
		}
		return err
	}
	m.commits++
	return nil
}

func (m *turnCutRollbackTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return m.WithinTx(ctx, fn)
}

type turnCutRescueStub struct {
	workerports.CreditRescueRepository
	waitUntil *time.Time
	cleared   bool
	waitInTx  bool
	clearInTx bool
	clearErr  error
}

func (r *turnCutRescueStub) SetSessionTurnWait(ctx context.Context, _ int64, until time.Time) error {
	r.waitInTx, _ = ctx.Value(turnCutTxKey{}).(bool)
	r.waitUntil = &until
	return nil
}

func (r *turnCutRescueStub) ClearSessionTurnCut(ctx context.Context, _ int64) error {
	r.clearInTx, _ = ctx.Value(turnCutTxKey{}).(bool)
	if r.clearErr != nil {
		return r.clearErr
	}
	r.cleared = true
	return nil
}

type turnCutOutputsStub struct {
	workerports.ThreadOutputRepository
	posted   int
	inTx     bool
	insertFn func() error
}

func (o *turnCutOutputsStub) InsertSystemMessage(ctx context.Context, _ int64, _, _ string, _ []byte, _, _ *int64, _ time.Time) (int64, bool, error) {
	o.inTx, _ = ctx.Value(turnCutTxKey{}).(bool)
	if o.insertFn != nil {
		if err := o.insertFn(); err != nil {
			return 0, false, err
		}
	}
	o.posted++
	return 501, true, nil
}

func TestApplyTurnCutWaitRollsBackOnMessageFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	rescue := &turnCutRescueStub{}
	outputs := &turnCutOutputsStub{insertFn: func() error { return errors.New("insert failed") }}
	tx := &turnCutRollbackTx{onAbort: func() { rescue.waitUntil = nil }}
	svc := newTestService(tx, Stores{CreditRescue: rescue, ThreadOutputs: outputs}, nil, nil, &stubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})

	resetAt := now.Add(5 * time.Minute)
	cutAt := now.Add(-time.Minute)
	full := 100.0
	inputs := &creditFailoverInputs{
		board: domain.NewCreditBoard(
			[]domain.ToolAccount{{ID: 1, Provider: "anthropic"}},
			[]domain.QuotaWindow{{
				ToolAccountID: 1, WindowName: "5h", Utilization: &full,
				ResetsAt: &resetAt, MeasuredAt: now, Source: domain.QuotaSourceOutOfCredit, Reliability: domain.QuotaReliabilityOfficial,
			}},
			nil, now,
		),
	}
	blocked := creditBlockedSession{
		tool:     "claude",
		provider: "anthropic",
		account:  domain.SessionCreditAccount{AccountID: 1, Provider: "anthropic", Basis: domain.CreditBasisAccount},
		sess: workerports.CreditSession{
			SessionID:     11,
			Code:          "abcd1",
			AgentName:     "dev",
			MachineName:   "machine-a",
			TurnCutAt:     &cutAt,
			WorkThreadIDs: []int64{7207},
		},
	}

	done, count, events := svc.applyTurnCut(context.Background(), blocked, inputs, now)
	if !done || count != 0 || len(events) != 0 {
		t.Fatalf("expected handled with 0 events on failure, got done=%v count=%d events=%d", done, count, len(events))
	}
	if !rescue.waitInTx || !outputs.inTx {
		t.Fatalf("expected both writes inside WithinTx, got waitInTx=%v outputsInTx=%v", rescue.waitInTx, outputs.inTx)
	}
	if tx.rollbacks != 1 || tx.commits != 0 || rescue.waitUntil != nil {
		t.Fatalf("expected rollback of SetSessionTurnWait, got rollbacks=%d commits=%d waitUntil=%v", tx.rollbacks, tx.commits, rescue.waitUntil)
	}
}

func TestApplyTurnCutResumeRollsBackOnClearFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	rescue := &turnCutRescueStub{clearErr: errors.New("clear failed")}
	outputs := &turnCutOutputsStub{}
	tx := &turnCutRollbackTx{onAbort: func() { outputs.posted = 0 }}
	svc := newTestService(tx, Stores{CreditRescue: rescue, ThreadOutputs: outputs}, nil, nil, &stubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})

	waitUntil := now.Add(-time.Minute)
	cutAt := now.Add(-2 * time.Minute)
	zero := 0.0
	inputs := &creditFailoverInputs{
		board: domain.NewCreditBoard(
			[]domain.ToolAccount{{ID: 1, Provider: "anthropic"}},
			[]domain.QuotaWindow{{ToolAccountID: 1, Scope: "all", Utilization: &zero}},
			nil, now,
		),
	}
	blocked := creditBlockedSession{
		tool:     "claude",
		provider: "anthropic",
		account:  domain.SessionCreditAccount{AccountID: 1, Provider: "anthropic", Basis: domain.CreditBasisAccount},
		sess: workerports.CreditSession{
			SessionID:     11,
			Code:          "abcd1",
			AgentName:     "dev",
			MachineName:   "machine-a",
			TurnCutAt:     &cutAt,
			TurnWaitUntil: &waitUntil,
			WorkThreadIDs: []int64{7207},
		},
	}

	done, count, events := svc.applyTurnCut(context.Background(), blocked, inputs, now)
	if !done || count != 0 || len(events) != 0 {
		t.Fatalf("expected handled with 0 events on failure, got done=%v count=%d events=%d", done, count, len(events))
	}
	if !outputs.inTx || !rescue.clearInTx {
		t.Fatalf("expected both writes inside WithinTx, got outputsInTx=%v clearInTx=%v", outputs.inTx, rescue.clearInTx)
	}
	if tx.rollbacks != 1 || tx.commits != 0 || outputs.posted != 0 {
		t.Fatalf("expected rollback of wake line, got rollbacks=%d commits=%d posted=%d", tx.rollbacks, tx.commits, outputs.posted)
	}

	// Next tick after rollback must not find the slot already claimed.
	rescue.clearErr = nil
	done, count, events = svc.applyTurnCut(context.Background(), blocked, inputs, now.Add(time.Second))
	if !done || count != 1 || len(events) != 1 {
		t.Fatalf("expected retry to succeed with 1 event, got done=%v count=%d events=%d", done, count, len(events))
	}
	if tx.commits != 1 || outputs.posted != 1 || !rescue.cleared {
		t.Fatalf("expected commit after retry, got commits=%d posted=%d cleared=%v", tx.commits, outputs.posted, rescue.cleared)
	}
}
