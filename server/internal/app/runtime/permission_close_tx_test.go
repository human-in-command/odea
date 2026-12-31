package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
)

type permCloseTxKey struct{}

type permCloseRollbackTx struct {
	rollbacks int
	commits   int
	onAbort   func()
}

func (m *permCloseRollbackTx) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	txCtx := context.WithValue(ctx, permCloseTxKey{}, true)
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

func (m *permCloseRollbackTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return m.WithinTx(ctx, fn)
}

type permCloseAuditFailRepo struct {
	runtimeports.PermissionRepository
	closed    bool
	closeInTx bool
	auditInTx bool
	auditErr  error
	request   domain.PermissionRequest
}

func (r *permCloseAuditFailRepo) ClosePermissionRequest(ctx context.Context, _ string, _ int64, _, _ string, _ time.Time) (bool, error) {
	r.closeInTx, _ = ctx.Value(permCloseTxKey{}).(bool)
	r.closed = true
	return true, nil
}

func (r *permCloseAuditFailRepo) RecordAuditLog(ctx context.Context, _ domain.AuditLogEntry) error {
	r.auditInTx, _ = ctx.Value(permCloseTxKey{}).(bool)
	return r.auditErr
}

func (r *permCloseAuditFailRepo) GetPermissionRequest(context.Context, string) (domain.PermissionRequest, error) {
	return r.request, nil
}

type permCloseSessStub struct {
	runtimeports.SessionStore
}

func (permCloseSessStub) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, nil
}

func TestCloseDuePermissionRequestRollsBackOnAuditFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	req := domain.PermissionRequest{
		ID: 3, RequestID: "req-1", SessionID: 10, MachineID: 2,
		State: "open", ExpiresOn: now.Add(-time.Minute),
	}
	repo := &permCloseAuditFailRepo{
		auditErr: errors.New("audit insert failed"),
		request:  req,
	}
	tx := &permCloseRollbackTx{onAbort: func() { repo.closed = false }}
	svc := NewService(tx, Stores{Permissions: repo}, permCloseSessStub{}, nil, nil, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})

	if _, err := svc.closeDuePermissionRequest(context.Background(), req); err == nil {
		t.Fatal("expected error when RecordAuditLog fails")
	}
	if !repo.closeInTx || !repo.auditInTx {
		t.Fatalf("expected both writes inside WithinTx, got closeInTx=%v auditInTx=%v", repo.closeInTx, repo.auditInTx)
	}
	if tx.rollbacks != 1 || tx.commits != 0 || repo.closed {
		t.Fatalf("expected rollback of ClosePermissionRequest, got rollbacks=%d commits=%d closed=%v", tx.rollbacks, tx.commits, repo.closed)
	}
}
