package content

import (
	"cmp"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type commitTx struct {
	depth     int
	opened    int
	committed bool
}

func (tx *commitTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if tx.depth == 0 {
		tx.opened++
	}
	tx.depth++
	err := fn(ctx)
	tx.depth--
	if tx.depth == 0 && err == nil {
		tx.committed = true
	}
	return err
}

func (tx *commitTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return tx.WithinTx(ctx, fn)
}

type memberThreads struct {
	contentports.ThreadScopeRepository
}

func (memberThreads) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: id, State: domain.ThreadStateOpen, OwnerUserID: &owner}, nil
}

func (memberThreads) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type humanAgents struct {
	contentports.ThreadAgentRepository
}

func (humanAgents) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 77, nil
}

type attachmentRows struct {
	contentports.AttachmentRepository
}

func (attachmentRows) CreateAttachment(_ context.Context, a domain.Attachment, _ time.Time) (domain.Attachment, error) {
	a.ID = 300
	return a, nil
}

type deckNature struct {
	contentports.DeckMetadataRepository
	err error
}

func (d deckNature) RefreshDeckNature(context.Context, int64) error { return d.err }

type objects struct {
	ports.ObjectStore
	deleted []string
}

func (o *objects) Put(_ context.Context, key, contentType string, _ int64, body io.Reader) (ports.ObjectMeta, error) {
	n, err := io.Copy(io.Discard, body)
	return ports.ObjectMeta{Key: key, ContentType: contentType, SizeBytes: n}, err
}

func (o *objects) Delete(_ context.Context, key string) error {
	o.deleted = append(o.deleted, key)
	return nil
}

func TestAddDeckFileLeavesNothingHalfDone(t *testing.T) {
	t.Parallel()
	failure := errors.New("nature write failed")
	for _, tt := range []struct {
		name string
		err  error
	}{{name: "the last write fails", err: failure}, {name: "every write succeeds"}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &deckInsertStubRepo{
				lock:           contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
				deckState:      string(domain.DeckStateReady),
				deckRound:      1,
				insertedFileID: 99,
				appendedMsgID:  501,
			}
			tx, store := &commitTx{}, &objects{}
			svc := NewService(tx, Stores{
				Threads: memberThreads{}, ThreadAgents: humanAgents{}, Attachments: attachmentRows{},
				DeckSectionInserts: repo, DeckFileInserts: repo, DeckLifecycle: fileLifecycleStub{repo: repo}, DeckFileMessages: repo,
				ThreadMessages: repo, DeckMetadata: deckNature{err: tt.err},
			}, store, ports.NewFakeClock(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
			published := 0
			_, err := svc.AddDeckFile(context.Background(), AddDeckFileInput{
				Upload:  UploadAttachmentInput{Name: "notes.txt", Data: []byte("notes")},
				Publish: func(context.Context, int64, int64) { published++ },
				Place: DepositDeckFileInput{
					Actor:    domain.Actor{Kind: domain.ActorOperator, UserID: 1},
					Thread:   domain.ThreadSummary{ID: 10},
					ThreadID: 10,
					Deck:     domain.Deck{ID: 5, ThreadID: 10, Title: "Spec"},
					AgentID:  77,
					WhoName:  "operator",
				},
			})
			if !errors.Is(err, tt.err) {
				t.Fatalf("AddDeckFile error = %v, want %v", err, tt.err)
			}
			wantCommit := tt.err == nil
			wantDone := 0
			if wantCommit {
				wantDone = 1
			}
			if tx.opened != 1 || tx.committed != wantCommit || published != wantDone || len(store.deleted) != 1-wantDone {
				t.Fatalf("tx opened=%d committed=%v published=%d deleted=%v", tx.opened, tx.committed, published, store.deleted)
			}
		})
	}
}

type pinDocuments struct {
	contentports.DocumentRepository
	doc domain.Document
}

func (p pinDocuments) GetDocument(context.Context, int64, int64) (domain.Document, error) {
	return p.doc, nil
}

func TestSetDocumentPinAnswersWhatIsStored(t *testing.T) {
	t.Parallel()
	deckID := int64(5)
	failure := errors.New("pin write failed")
	for _, tt := range []struct {
		name      string
		deckID    *int64
		writeErr  error
		wantPin   bool
		wantWrite int
	}{
		{name: "a document with a panel document is pinned", deckID: &deckID, wantPin: true, wantWrite: 1},
		{name: "the write fails", deckID: &deckID, writeErr: failure, wantWrite: 1},
		{name: "no panel document holds no pin"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &docLifecycleRepo{pinErr: tt.writeErr}
			svc := NewService(&commitTx{}, Stores{
				Threads: memberThreads{}, DeckMetadata: repo,
				Documents: pinDocuments{doc: domain.Document{ID: 20, DeckID: tt.deckID}},
			}, nil, ports.NewFakeClock(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
			res, err := svc.SetDocumentPin(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20, "operator", true)
			if !errors.Is(err, tt.writeErr) {
				t.Fatalf("SetDocumentPin error = %v, want %v", err, tt.writeErr)
			}
			if (res.PinnedAt != nil) != tt.wantPin || (res.PinnedBy != nil) != tt.wantPin || repo.pinCalls != tt.wantWrite {
				t.Fatalf("pin = (%v, %v), writes = %d", res.PinnedAt, res.PinnedBy, repo.pinCalls)
			}
		})
	}
}

type unreadableDeck struct {
	contentports.DeckReadRepository
	err error
}

func (u unreadableDeck) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return domain.Deck{}, u.err
}

type noOtherHuman struct {
	contentports.DeckReviewRepository
}

func (noOtherHuman) ListOperatorHumanAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}

func TestFileDocumentsStopsOnAFailedStep(t *testing.T) {
	t.Parallel()
	failure := errors.New("database down")
	for _, tt := range []struct {
		name                       string
		actorErr, threadErr, write error
		deckErr                    error
		threadState                string
	}{
		{name: "the actor cannot be read", actorErr: failure},
		{name: "the thread cannot be read", threadErr: failure},
		{name: "the deck cannot be read", deckErr: failure},
		{name: "the last write fails", threadState: "closed", write: failure},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &uiDocsTestRepo{updateFiled: tt.write}
			tx := &commitTx{}
			svc := NewService(tx, Stores{
				Threads: memberThreads{}, Decks: unreadableDeck{err: tt.deckErr}, DeckReviews: noOtherHuman{},
				UIDocActions: repo, ThreadMessages: repo,
				DeckLifecycle: reviewVersionStub{state: domain.DeckStateDraft, round: 1},
			}, nil, ports.NewFakeClock(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
			woken := 0
			_, _, err := svc.FileDocuments(context.Background(), FileDocumentsInput{
				Actor: domain.Actor{Kind: domain.ActorOperator, UserID: 1},
				Decks: []FilingDeck{{DeckID: 2, ThreadID: 10, Audience: "human", ThreadState: cmp.Or(tt.threadState, "open")}},
				LookupActor: func(context.Context, domain.Actor) (int64, *int64, string, error) {
					return 0, nil, "operator", tt.actorErr
				},
				LoadThread: func(context.Context, domain.Actor, int64, bool) (domain.ThreadSummary, error) {
					return domain.ThreadSummary{ID: 10}, tt.threadErr
				},
				PublishMessage: func(context.Context, int64, int64) { woken++ },
			})
			if !errors.Is(err, failure) {
				t.Fatalf("FileDocuments error = %v, want %v", err, failure)
			}
			if tx.committed || woken != 0 {
				t.Fatalf("committed=%v woken=%d", tx.committed, woken)
			}
		})
	}
}
