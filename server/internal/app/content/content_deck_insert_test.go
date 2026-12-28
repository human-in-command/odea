package content

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type deckInsertStubTx struct{ calls int }

func (tx *deckInsertStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

func (tx *deckInsertStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

type deckInsertStubRepo struct {
	contentports.ThreadMessageRepository
	lock              contentports.LockedBlockDeck
	maxPos            int
	afterPos          int
	shiftedFrom       int
	insertedSectionID int64
	sectionVerPos     int
	deckState         string
	deckRound         int
	advancedRound     int
	insertedFileID    int64
	fileParams        contentports.InsertAttachmentBlockParams
	lastMsgFound      bool
	lastMsgID         int64
	lastMsgRaw        []byte
	lastMsgAt         time.Time
	intervening       bool
	updatedMsgID      int64
	updatedMsgText    string
	appendedMsgID     int64
	appendedEvent     string
}

func (r *deckInsertStubRepo) LockDeckAttachmentForSection(_ context.Context, _, _ int64) (contentports.LockedBlockDeck, error) {
	return r.lock, nil
}

func (r *deckInsertStubRepo) GetDeckMaxBlockPosition(_ context.Context, _ int64) (int, error) {
	return r.maxPos, nil
}

func (r *deckInsertStubRepo) GetDeckPanelMaxPositionAfter(_ context.Context, _, _ int64) (int, error) {
	return r.afterPos, nil
}

func (r *deckInsertStubRepo) ShiftDeckBlocksForSection(_ context.Context, _ int64, fromPosition int) error {
	r.shiftedFrom = fromPosition
	return nil
}

func (r *deckInsertStubRepo) InsertSectionBlock(_ context.Context, _, _ int64, _ int, _ string, _ int64, _ time.Time) (int64, error) {
	return r.insertedSectionID, nil
}

func (r *deckInsertStubRepo) InsertSectionBlockVersion(_ context.Context, _ int64, _ string, pos int, _ int64, _ time.Time) error {
	r.sectionVerPos = pos
	return nil
}

func (r *deckInsertStubRepo) LockDeckAttachmentForFile(_ context.Context, _, _ int64) (contentports.LockedBlockDeck, error) {
	return r.lock, nil
}

func (r *deckInsertStubRepo) LockDeckForFile(_ context.Context, _ int64) (string, int, error) {
	return r.deckState, r.deckRound, nil
}

type fileLifecycleStub struct {
	contentports.DeckLifecycleRepository
	repo *deckInsertStubRepo
}

func (s fileLifecycleStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return contentports.DeckVersion{State: domain.DeckState(s.repo.deckState), Round: s.repo.deckRound}, nil
}

func (s fileLifecycleStub) AdvanceDeckToNextRound(context.Context, int64) (int, error) {
	s.repo.advancedRound = s.repo.deckRound + 1
	return s.repo.advancedRound, nil
}

func (r *deckInsertStubRepo) ShiftDeckBlocksForFile(_ context.Context, _ int64, fromPosition int) error {
	r.shiftedFrom = fromPosition
	return nil
}

func (r *deckInsertStubRepo) InsertAttachmentBlock(_ context.Context, in contentports.InsertAttachmentBlockParams) (int64, error) {
	r.fileParams = in
	return r.insertedFileID, nil
}

func (r *deckInsertStubRepo) InsertAttachmentBlockVersion(_ context.Context, _ contentports.InsertAttachmentBlockVersionParams) error {
	return nil
}

func (r *deckInsertStubRepo) LockLastDeckFileMessage(_ context.Context, _, _, _ int64) (int64, []byte, time.Time, bool, error) {
	return r.lastMsgID, r.lastMsgRaw, r.lastMsgAt, r.lastMsgFound, nil
}

func (r *deckInsertStubRepo) HasInterveningThreadMessage(_ context.Context, _, _ int64) (bool, error) {
	return r.intervening, nil
}

func (r *deckInsertStubRepo) UpdateGroupedDeckFileMessage(_ context.Context, messageID int64, content string, _ []byte) error {
	r.updatedMsgID = messageID
	r.updatedMsgText = content
	return nil
}

func (r *deckInsertStubRepo) AppendThreadSystemMessage(_ context.Context, _ domain.ThreadSummary, _ *int64, _ *int64, _ string, event string, _ json.RawMessage, _ time.Time) (int64, error) {
	r.appendedEvent = event
	return r.appendedMsgID, nil
}

func TestAddDeckSection(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &deckInsertStubRepo{
		lock:              contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
		afterPos:          4,
		insertedSectionID: 88,
	}
	tx := &deckInsertStubTx{}
	svc := NewService(tx, Stores{Threads: personalThreads{ownerUserID: 1}, DeckSectionInserts: repo}, nil, clk, domain.SecretKeyRing{})

	after := int64(3)
	id, err := svc.AddDeckSection(
		context.Background(),
		domain.Actor{Kind: domain.ActorOperator, UserID: 1},
		domain.Deck{ID: 5, ThreadID: 10},
		10, 77, "Section title", &after,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 88 || tx.calls != 1 || repo.shiftedFrom != 5 || repo.sectionVerPos != 5 {
		t.Fatalf("unexpected insert state: id=%d tx=%d shift=%d verPos=%d", id, tx.calls, repo.shiftedFrom, repo.sectionVerPos)
	}
}

func TestDepositDeckFileAdvancesReviewedRoundAndGroupsMessage(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 2, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	prevRaw, _ := json.Marshal(map[string]any{
		"actor":       map[string]any{"kind": "agent", "name": "Dev"},
		"deck":        true,
		"document_id": 5,
		"files":       1,
		"blocks":      []int64{10},
		"last_at":     "2026-12-20T12:00:00Z",
	})
	repo := &deckInsertStubRepo{
		lock:           contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
		maxPos:         2,
		deckState:      string(domain.DeckStateReady),
		deckRound:      2,
		insertedFileID: 99,
		lastMsgFound:   true,
		lastMsgID:      501,
		lastMsgRaw:     prevRaw,
		lastMsgAt:      now.Add(-2 * time.Minute),
	}
	tx := &deckInsertStubTx{}
	svc := NewService(tx, Stores{
		Threads:            personalThreads{ownerUserID: 1},
		DeckSectionInserts: repo,
		DeckFileInserts:    repo,
		DeckLifecycle:      fileLifecycleStub{repo: repo},
		DeckFileMessages:   repo,
		ThreadMessages:     repo,
	}, nil, clk, domain.SecretKeyRing{})

	res, err := svc.DepositDeckFile(context.Background(), DepositDeckFileInput{
		Actor:        domain.Actor{Kind: domain.ActorOperator, UserID: 1},
		Thread:       domain.ThreadSummary{ID: 10},
		ThreadID:     10,
		Deck:         domain.Deck{ID: 5, ThreadID: 10, Title: "Spec"},
		AgentID:      77,
		WhoName:      "Louis",
		AttachmentID: 300,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.BlockID != 99 || res.Round != 2 || res.MsgID != 501 || !res.Grouped {
		t.Fatalf("unexpected deposit result: %+v", res)
	}
	if repo.updatedMsgID != 501 || repo.shiftedFrom != 3 || repo.fileParams.Position != 3 {
		t.Fatalf("unexpected repo state: updatedMsg=%d shift=%d pos=%d", repo.updatedMsgID, repo.shiftedFrom, repo.fileParams.Position)
	}

	repo.deckState = string(domain.DeckStateReviewed)
	repo.lastMsgFound = false
	res2, err := NewService(tx, Stores{
		Threads:            personalThreads{ownerUserID: 1},
		DeckSectionInserts: repo,
		DeckFileInserts:    repo,
		DeckLifecycle:      fileLifecycleStub{repo: repo},
		DeckFileMessages:   repo,
		ThreadMessages:     repo,
	}, nil, clk, domain.SecretKeyRing{}).DepositDeckFile(context.Background(), DepositDeckFileInput{
		Actor:        domain.Actor{Kind: domain.ActorOperator, UserID: 1},
		Thread:       domain.ThreadSummary{ID: 10},
		ThreadID:     10,
		Deck:         domain.Deck{ID: 5, ThreadID: 10, Title: "Spec"},
		AgentID:      77,
		WhoName:      "Louis",
		AttachmentID: 301,
	})
	if err != nil {
		t.Fatalf("unexpected error on reviewed deck: %v", err)
	}
	if repo.advancedRound != 3 || res2.Round != 3 || res2.MsgID != 0 || res2.Grouped {
		t.Fatalf("expected reviewed deck to advance to draft round 3 without message, got round=%d res=%+v", repo.advancedRound, res2)
	}
}
