package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type writeTxContextKey struct{}

type recordingRollbackTx struct {
	rollbacks int
	commits   int
	onAbort   func()
}

func (m *recordingRollbackTx) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	txCtx := context.WithValue(ctx, writeTxContextKey{}, true)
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

func (m *recordingRollbackTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return m.WithinTx(ctx, fn)
}

type receiptTxStub struct {
	messagingports.ReceiptRepository
	receipts   map[int64]int64
	upsertInTx bool
}

func (r *receiptTxStub) GetSessionLiveness(context.Context, int64) (domain.SessionLiveness, error) {
	return domain.SessionLiveness{}, nil
}

func (r *receiptTxStub) UpsertThreadReceipt(ctx context.Context, rec domain.ThreadReceipt) error {
	r.upsertInTx, _ = ctx.Value(writeTxContextKey{}).(bool)
	r.receipts[rec.ThreadID] = rec.ReceivedUpto
	return nil
}

type deliveryTxFailStub struct {
	messagingports.MessageDeliveryRepository
	markInTx bool
	err      error
}

func (d *deliveryTxFailStub) MarkRequestStatusesReceived(ctx context.Context, _, _ int64, _ []int64, _ string, _ time.Time) error {
	d.markInTx, _ = ctx.Value(writeTxContextKey{}).(bool)
	return d.err
}

type recordingMessagingBus struct {
	ports.EventBus
	published int
}

func (b *recordingMessagingBus) Publish(context.Context, string, ports.Event) error {
	b.published++
	return nil
}

func TestRecordListMessagesReceiptRollsBackOnSecondWriteFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	receipts := &receiptTxStub{receipts: make(map[int64]int64)}
	delivery := &deliveryTxFailStub{err: errors.New("mark failed")}
	bus := &recordingMessagingBus{}
	tx := &recordingRollbackTx{
		onAbort: func() { receipts.receipts = make(map[int64]int64) },
	}
	svc := NewService(tx, Stores{
		Receipts:        receipts,
		MessageDelivery: delivery,
	}, nil, bus, entryMandateClock{now: now})

	ownerID := int64(7)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 5, SessionID: 12}
	thread := domain.Thread{ID: 33, OwnerUserID: &ownerID}
	part := &domain.ThreadParticipant{ThreadID: 33, AgentID: 5}
	msgs := []domain.Message{{ID: 101, ThreadID: 33, Kind: domain.MessageKindRequest}}

	if _, err := svc.recordListMessagesReceipt(context.Background(), actor, thread, part, msgs); err == nil {
		t.Fatal("expected error when MarkRequestStatusesReceived fails")
	}
	if !receipts.upsertInTx || !delivery.markInTx {
		t.Fatalf("expected both writes inside WithinTx, got upsertInTx=%v markInTx=%v", receipts.upsertInTx, delivery.markInTx)
	}
	if tx.rollbacks != 1 || tx.commits != 0 || len(receipts.receipts) != 0 {
		t.Fatalf("expected rollback with empty receipts, got rollbacks=%d commits=%d receipts=%v", tx.rollbacks, tx.commits, receipts.receipts)
	}
	if bus.published != 0 {
		t.Fatalf("expected no bus events on rollback, got %d", bus.published)
	}
}

type rejectBreadcrumbFailRepo struct {
	entryMandateStubRepo
	messagingports.ThreadReadRepository
	rejectedInTx   bool
	breadcrumbInTx bool
	breadcrumbErr  error
}

func (r *rejectBreadcrumbFailRepo) LoadVisibleThread(context.Context, int64, int64) (messagingports.VisibleThreadMeta, error) {
	return messagingports.VisibleThreadMeta{ID: r.thread.ID, Scope: r.thread.Scope, OwnerUserID: r.thread.OwnerUserID}, nil
}

func (r *rejectBreadcrumbFailRepo) RejectPendingEntryRequest(ctx context.Context, reqID int64, _ *int64, note *string) (bool, error) {
	r.rejectedInTx, _ = ctx.Value(writeTxContextKey{}).(bool)
	r.deletedReqID = reqID
	r.decisionNote = note
	return true, nil
}

func (r *rejectBreadcrumbFailRepo) InsertSignalBreadcrumb(ctx context.Context, _ int64, _ int64, _ string, _ *int64, _ time.Time, _ *int64) (int64, error) {
	r.breadcrumbInTx, _ = ctx.Value(writeTxContextKey{}).(bool)
	return 0, r.breadcrumbErr
}

func TestRejectJoinRequestRollsBackOnBreadcrumbFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, PlatformAdmin: true, AgentID: 99}
	repo := &rejectBreadcrumbFailRepo{
		entryMandateStubRepo: entryMandateStubRepo{
			thread: domain.Thread{ID: 10, Scope: "personal", OwnerUserID: &admin.UserID},
			pending: []messagingports.PendingEntryRequestRow{
				{ID: 101, AgentID: 11, SessionID: 21, AgentName: "worker-a", MachineName: "host-a", SessionCode: "c1111"},
			},
		},
		breadcrumbErr: errors.New("breadcrumb insert failed"),
	}
	tx := &recordingRollbackTx{
		onAbort: func() {
			repo.deletedReqID = 0
			repo.decisionNote = nil
		},
	}
	svc := NewService(tx, Stores{
		ThreadQueries:       repo,
		ParticipantReads:    repo,
		AgentIdentity:       repo,
		ThreadEntry:         repo,
		ThreadEntryRequests: repo,
		ThreadRead:          repo,
	}, nil, nil, entryMandateClock{now: now})

	if _, err := svc.RejectJoinRequest(context.Background(), admin, 10, "#c1111", "full"); !errors.Is(err, repo.breadcrumbErr) {
		t.Fatalf("expected breadcrumb error %v, got %v", repo.breadcrumbErr, err)
	}
	if !repo.rejectedInTx || !repo.breadcrumbInTx {
		t.Fatalf("expected both writes inside WithinTx, got rejectedInTx=%v breadcrumbInTx=%v", repo.rejectedInTx, repo.breadcrumbInTx)
	}
	if tx.rollbacks != 1 || tx.commits != 0 || repo.deletedReqID != 0 {
		t.Fatalf("expected rollback of entry request, got rollbacks=%d commits=%d deletedReqID=%d", tx.rollbacks, tx.commits, repo.deletedReqID)
	}
}
