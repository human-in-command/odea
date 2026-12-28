package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type blockMoveStubTx struct{ calls int }

func (tx *blockMoveStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

func (tx *blockMoveStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

type blockMoveStubRepo struct {
	lock      contentports.LockedBlockDeck
	target    contentports.BlockMoveTarget
	order     []contentports.BlockOrderRow
	positions map[int64]int
	bumpedVer int
	inserted  bool
}

func (r *blockMoveStubRepo) LockBlockDeckAttachment(_ context.Context, _, _ int64) (contentports.LockedBlockDeck, error) {
	return r.lock, nil
}

func (r *blockMoveStubRepo) LoadBlockForMove(_ context.Context, _ int64) (contentports.BlockMoveTarget, error) {
	return r.target, nil
}

func (r *blockMoveStubRepo) ListDeckBlockOrder(_ context.Context, _ int64) ([]contentports.BlockOrderRow, error) {
	return r.order, nil
}

func (r *blockMoveStubRepo) UpdateBlockPosition(_ context.Context, blockID int64, position int) error {
	if r.positions == nil {
		r.positions = make(map[int64]int)
	}
	r.positions[blockID] = position
	return nil
}

func (r *blockMoveStubRepo) BumpMovedBlockVersion(_ context.Context, _ int64, version int, _ int64, _ *int64, _ time.Time) error {
	r.bumpedVer = version
	return nil
}

func (r *blockMoveStubRepo) InsertMoveBlockVersion(_ context.Context, _ int64, _ int, _ *string, _ *int64, _ *string, _ int, _ *string, _ int64, _ *int64, _ time.Time) error {
	r.inserted = true
	return nil
}

func TestMoveBlock(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	t.Run("moves panel and its contents to top", func(t *testing.T) {
		t.Parallel()
		repo := &blockMoveStubRepo{
			lock:   contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
			target: contentports.BlockMoveTarget{DeckID: 5, BlkType: "text", BlkVer: 2},
			order: []contentports.BlockOrderRow{
				{ID: 1, PanelID: 1, BlkType: "text"},
				{ID: 2, PanelID: 2, BlkType: "text"},
				{ID: 3, PanelID: 2, BlkType: "attachment"},
			},
		}
		tx := &blockMoveStubTx{}
		svc := NewService(tx, Stores{Threads: personalThreads{ownerUserID: 1}, BlockMoves: repo, DeckLifecycle: &roundOpenerStub{}}, nil, clk, domain.SecretKeyRing{})
		zero := int64(0)
		if err := svc.MoveBlock(context.Background(), op, 10, 2, 7, nil, MoveBlockInput{Version: 2, After: &zero}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tx.calls != 1 || repo.bumpedVer != 3 || !repo.inserted {
			t.Fatalf("unexpected tx/version state: tx=%d ver=%d inserted=%v", tx.calls, repo.bumpedVer, repo.inserted)
		}
		if repo.positions[2] != 1 || repo.positions[3] != 2 || repo.positions[1] != 3 {
			t.Fatalf("unexpected new positions: %+v", repo.positions)
		}
	})

	t.Run("refuses moving block after itself", func(t *testing.T) {
		t.Parallel()
		repo := &blockMoveStubRepo{
			lock:   contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
			target: contentports.BlockMoveTarget{DeckID: 5, BlkType: "text", BlkVer: 1},
			order: []contentports.BlockOrderRow{
				{ID: 1, PanelID: 1, BlkType: "text"},
			},
		}
		tx := &blockMoveStubTx{}
		svc := NewService(tx, Stores{Threads: personalThreads{ownerUserID: 1}, BlockMoves: repo, DeckLifecycle: &roundOpenerStub{}}, nil, clk, domain.SecretKeyRing{})
		selfID := int64(1)
		err := svc.MoveBlock(context.Background(), op, 10, 1, 7, nil, MoveBlockInput{Version: 1, After: &selfID})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 422 {
			t.Fatalf("expected 422 refusal, got %v", err)
		}
		if repo.inserted {
			t.Fatal("expected no persistence on invalid target")
		}
	})
}
