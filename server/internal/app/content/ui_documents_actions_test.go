package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type uiDocsTestTx struct{}

func (uiDocsTestTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (uiDocsTestTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type uiDocsTestRepo struct {
	contentports.ThreadMessageRepository

	visible    bool
	visibleErr error
	filedAt    *time.Time
	filedAtErr error

	upsertErr   error
	seedErr     error
	updateFiled error
	markRevErr  error
	takeOutErr  error
	openedErr   error
	appendErr   error

	upsertedIDs  []int64
	seededIDs    []int64
	filedCalls   []*time.Time
	reviewedIDs  []int64
	reviewedBy   []int64
	takenOutArgs []bool
	openedClear  []bool
	appendedEvs  []string
	nextMsgID    int64
}

func (r *uiDocsTestRepo) IsDeckVisibleInThread(_ context.Context, _, _, _ int64) (bool, error) {
	return r.visible, r.visibleErr
}

func (r *uiDocsTestRepo) GetDeckReadFiledAt(_ context.Context, _, _ int64) (*time.Time, error) {
	return r.filedAt, r.filedAtErr
}

func (r *uiDocsTestRepo) UpsertDeckReadMarker(_ context.Context, _, deckID int64, _ time.Time) error {
	r.upsertedIDs = append(r.upsertedIDs, deckID)
	return r.upsertErr
}

func (r *uiDocsTestRepo) SeedDeckReadRow(_ context.Context, _, deckID int64, _ time.Time) error {
	r.seededIDs = append(r.seededIDs, deckID)
	return r.seedErr
}

func (r *uiDocsTestRepo) UpdateDeckReadFiled(_ context.Context, _, _ int64, _ time.Time, signalledAt *time.Time) error {
	r.filedCalls = append(r.filedCalls, signalledAt)
	return r.updateFiled
}

func (r *uiDocsTestRepo) MarkHumanDeckReviewed(_ context.Context, userID, deckID int64, _ string, _ *int, _ time.Time) error {
	r.reviewedBy = append(r.reviewedBy, userID)
	r.reviewedIDs = append(r.reviewedIDs, deckID)
	return r.markRevErr
}

func (r *uiDocsTestRepo) UpdateDeckReadTakenOut(_ context.Context, _, _ int64, _ time.Time, resetToNew bool) error {
	r.takenOutArgs = append(r.takenOutArgs, resetToNew)
	return r.takeOutErr
}

func (r *uiDocsTestRepo) UpdateDeckReadOpened(_ context.Context, _, _ int64, _ time.Time, clearFiled bool) error {
	r.openedClear = append(r.openedClear, clearFiled)
	return r.openedErr
}

func (r *uiDocsTestRepo) AppendThreadSystemMessage(
	_ context.Context,
	_ domain.ThreadSummary,
	_ *int64,
	_ *int64,
	_ string,
	event string,
	_ json.RawMessage,
	_ time.Time,
) (int64, error) {
	if r.appendErr != nil {
		return 0, r.appendErr
	}
	r.appendedEvs = append(r.appendedEvs, event)
	r.nextMsgID++
	return r.nextMsgID, nil
}

func newUIDocsActionsTestService(repo *uiDocsTestRepo) *Service {
	return NewService(uiDocsTestTx{}, Stores{
		UIDocActions:   repo,
		UIDocVisits:    repo,
		ThreadMessages: repo,
		DeckLifecycle:  reviewVersionStub{state: domain.DeckStateReady, round: 1},
	}, nil, nil, domain.SecretKeyRing{})
}

func TestFileUIDocuments(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &uiDocsTestRepo{nextMsgID: 900}
	svc := newUIDocsActionsTestService(repo)

	res, err := svc.FileUIDocuments(context.Background(), FileUIDocumentsInput{
		UserID: 7,
		Now:    now,
		Items: []UIFileDocumentItem{
			{DeckID: 1, ThreadID: 10, AlreadyFiled: true},
			{
				DeckID:             2,
				ThreadID:           11,
				NotifyImmediate:    true,
				RecordNotification: true,
				SystemMessage: &UIDeckSystemMessage{
					Thread:        domain.ThreadSummary{ID: 11},
					CausedByAgent: 42,
					Content:       "Review summary",
					EventData:     json.RawMessage(`{"deck_id":2}`),
				},
			},
			{DeckID: 3, ThreadID: 12, NotifyImmediate: true, RecordNotification: true},
			{DeckID: 4, ThreadID: 13},
		},
	})
	if err != nil {
		t.Fatalf("FileUIDocuments error: %v", err)
	}
	if !slices.Equal(repo.reviewedBy, []int64{7, 7, 7}) {
		t.Fatalf("reviewed by %v, want the filing reader alone", repo.reviewedBy)
	}
	if len(res.Already) != 1 || res.Already[0] != 1 {
		t.Fatalf("Already = %v, want [1]", res.Already)
	}
	if len(res.Filed) != 3 || res.Filed[0] != 2 || res.Filed[1] != 3 || res.Filed[2] != 4 {
		t.Fatalf("Filed = %v, want [2 3 4]", res.Filed)
	}
	if len(res.Notifications) != 2 {
		t.Fatalf("Notifications len = %d, want 2", len(res.Notifications))
	}
	if res.Notifications[0].MsgID != 901 || res.Notifications[1].MsgID != 0 {
		t.Fatalf("Notifications = %+v, want MsgIDs 901 and 0", res.Notifications)
	}
	if len(repo.appendedEvs) != 1 || repo.appendedEvs[0] != "document" {
		t.Fatalf("appended events = %v, want [document]", repo.appendedEvs)
	}

	repoErr := &uiDocsTestRepo{updateFiled: errors.New("boom")}
	svcErr := newUIDocsActionsTestService(repoErr)
	if _, err := svcErr.FileUIDocuments(context.Background(), FileUIDocumentsInput{
		UserID: 7,
		Now:    now,
		Items:  []UIFileDocumentItem{{DeckID: 2, ThreadID: 11}},
	}); err == nil {
		t.Fatalf("expected error from UpdateDeckReadFiled")
	}
}

func TestTakeOutUIDocuments(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &uiDocsTestRepo{}
	svc := newUIDocsActionsTestService(repo)

	resUnfile, err := svc.TakeOutUIDocuments(context.Background(), TakeOutUIDocumentsInput{
		UserID:     7,
		Now:        now,
		ResetToNew: false,
		Items: []UITakeOutDocumentItem{
			{DeckID: 1, State: "read"},
			{DeckID: 2, State: "filed"},
		},
	})
	if err != nil {
		t.Fatalf("unfile error: %v", err)
	}
	if len(resUnfile.Already) != 1 || resUnfile.Already[0] != 1 {
		t.Fatalf("unfile Already = %v, want [1]", resUnfile.Already)
	}
	if len(resUnfile.Done) != 1 || resUnfile.Done[0] != 2 {
		t.Fatalf("unfile Done = %v, want [2]", resUnfile.Done)
	}

	repo.seededIDs = nil
	repo.takenOutArgs = nil
	resNew, err := svc.TakeOutUIDocuments(context.Background(), TakeOutUIDocumentsInput{
		UserID:     7,
		Now:        now,
		ResetToNew: true,
		Items: []UITakeOutDocumentItem{
			{DeckID: 3, State: "new"},
			{DeckID: 4, State: "read"},
			{DeckID: 5, State: "filed"},
		},
	})
	if err != nil {
		t.Fatalf("reset to new error: %v", err)
	}
	if len(resNew.Already) != 1 || resNew.Already[0] != 3 {
		t.Fatalf("reset Already = %v, want [3]", resNew.Already)
	}
	if len(resNew.Done) != 2 || len(repo.takenOutArgs) != 2 || !repo.takenOutArgs[0] || !repo.takenOutArgs[1] {
		t.Fatalf("reset Done = %v, takenOutArgs = %v, want 2 true", resNew.Done, repo.takenOutArgs)
	}
}

func TestIsDeckVisibleInThreadAndRecordVisit(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &uiDocsTestRepo{visible: true}
	svc := newUIDocsActionsTestService(repo)

	ok, err := svc.IsDeckVisibleInThread(context.Background(), 0, 2, 3)
	if err != nil || ok {
		t.Fatalf("invalid id guard = (%v, %v), want (false, nil)", ok, err)
	}
	ok, err = svc.IsDeckVisibleInThread(context.Background(), 1, 2, 3)
	if err != nil || !ok {
		t.Fatalf("valid visibility = (%v, %v), want (true, nil)", ok, err)
	}

	filedAt := now.Add(-time.Hour)
	repo.filedAt = &filedAt
	cameBack, err := svc.RecordUIDeckVisit(context.Background(), 1, 2, true, nil, now)
	if err != nil || !cameBack {
		t.Fatalf("visit with filed+news = (%v, %v), want (true, nil)", cameBack, err)
	}
	cameBack, err = svc.RecordUIDeckVisit(context.Background(), 1, 2, false, nil, now)
	if err != nil || cameBack {
		t.Fatalf("visit with filed+no-news = (%v, %v), want (false, nil)", cameBack, err)
	}
	repo.filedAt = nil
	cameBack, err = svc.RecordUIDeckVisit(context.Background(), 1, 2, true, nil, now)
	if err != nil || cameBack {
		t.Fatalf("visit with nil filedAt = (%v, %v), want (false, nil)", cameBack, err)
	}
	if len(repo.openedClear) != 3 || !repo.openedClear[0] || repo.openedClear[1] || repo.openedClear[2] {
		t.Fatalf("openedClear = %v, want [true false false]", repo.openedClear)
	}
}

func TestVisitOfAReplacedVersionRecordsNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	one := 1
	for state, recorded := range map[domain.DeckState]int{domain.DeckStateDraft: 1, domain.DeckStateReady: 0} {
		repo := &uiDocsTestRepo{visible: true}
		svc := newUIDocsActionsTestService(repo)
		svc.stores.DeckLifecycle = reviewVersionStub{state: state, round: 2}
		if _, err := svc.RecordUIDeckVisit(context.Background(), 1, 2, false, &one, now); err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		if len(repo.openedClear) != recorded {
			t.Errorf("visit of version 1, version 2 %s: recorded %d times, want %d", state, len(repo.openedClear), recorded)
		}
	}
}

func TestVisitOfFirstDraftRecordsNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	repo := &uiDocsTestRepo{visible: true}
	svc := newUIDocsActionsTestService(repo)
	svc.stores.DeckLifecycle = reviewVersionStub{state: domain.DeckStateDraft, round: 1}

	cameBack, err := svc.RecordUIDeckVisit(context.Background(), 1, 2, true, nil, now)
	if err != nil || cameBack {
		t.Fatalf("visit of first draft = (%v, %v), want (false, nil)", cameBack, err)
	}
	if len(repo.upsertedIDs) != 0 || len(repo.openedClear) != 0 {
		t.Fatalf("visit of first draft must not touch deck_reads: upserted=%v opened=%v", repo.upsertedIDs, repo.openedClear)
	}
}
