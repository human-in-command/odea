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

const (
	standingThread, sourceThread = int64(10), int64(20)
	pinnedDocument, pinnedFile   = int64(9), int64(70)
)

type crewPinStub struct {
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.AttachmentRepository
	pin         domain.CrewPinReading
	readsSource bool
}

func (stub *crewPinStub) ListCrewPins(_ context.Context, threadID, _ int64) ([]domain.CrewPinReading, error) {
	if threadID != standingThread {
		return nil, nil
	}
	return []domain.CrewPinReading{stub.pin}, nil
}

func (stub *crewPinStub) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}, nil
}

func (stub *crewPinStub) IsThreadParticipant(_ context.Context, threadID, _ int64) (bool, error) {
	return threadID == standingThread || stub.readsSource, nil
}

func (stub *crewPinStub) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (stub *crewPinStub) ListDecks(context.Context, int64, bool, int) ([]domain.Deck, error) {
	return nil, nil
}

func (stub *crewPinStub) GetDeck(_ context.Context, threadID, deckID int64, _ bool) (domain.Deck, error) {
	if threadID != sourceThread || deckID != pinnedDocument {
		return domain.Deck{}, domain.ErrNotFound
	}
	file := pinnedFile
	return domain.Deck{
		ID: pinnedDocument, ThreadID: sourceThread, OriginThreadSubject: "Private talk", IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, Title: "Rules",
		AttachedThreads: []domain.DeckThreadLink{{ThreadID: sourceThread, IsOrigin: true}},
		GlobalRemarks:   []domain.BlockRemark{{ID: 1, ThreadID: sourceThread}},
		Blocks:          []domain.Block{{ID: 3, ThreadID: sourceThread, AttachmentID: &file}},
	}, nil
}

func (stub *crewPinStub) GetDeckForRound(ctx context.Context, threadID, deckID int64, archived bool, _ int) (domain.Deck, []domain.DeckRoundSummary, error) {
	deck, err := stub.GetDeck(ctx, threadID, deckID, archived)
	return deck, nil, err
}

func (stub *crewPinStub) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func (stub *crewPinStub) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func (stub *crewPinStub) GetAttachment(_ context.Context, threadID, attachmentID int64) (domain.Attachment, error) {
	if threadID != sourceThread {
		return domain.Attachment{}, domain.ErrNotFound
	}
	return domain.Attachment{ID: attachmentID, ThreadID: sourceThread, Name: "plan.png"}, nil
}

func newCrewPinService() (*Service, *crewPinStub) {
	stub := &crewPinStub{pin: domain.CrewPinReading{
		DocumentID: pinnedDocument, SourceThreadID: sourceThread, PinnedAt: time.Unix(1, 0),
		Origin:   domain.StructureOrigin{CrewID: 3, Kind: domain.StructureObjectThread, Key: "daily", Constraint: "documents"},
		Audience: domain.CrewAudience{OwnerUserID: 1, HoldsSeat: true}, IsKept: true, IsReadByOwner: true, TakesPart: true,
	}}
	return NewService(nil, Stores{
		Threads: stub, Decks: stub, CrewPins: stub, DeckThreadPolicies: stub, Attachments: stub,
	}, nil, ports.NewFakeClock(time.Unix(2, 0)), domain.SecretKeyRing{}), stub
}

func TestACrewAgentReadsAPinnedDocumentAndNothingAroundIt(t *testing.T) {
	ctx, agent := context.Background(), domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 4, SessionID: 5}
	service, stub := newCrewPinService()
	deck, _, err := service.GetDeckForRound(ctx, agent, standingThread, pinnedDocument, false, 0)
	if err != nil || deck.Title != "Rules" || deck.IsOrigin || deck.AccessMode != domain.DeckAccessModeRead || deck.PinnedAt == nil || deck.StructureOrigin.Key != "daily" {
		t.Fatalf("read through the pin: %+v, %v", deck, err)
	}
	if deck.ThreadID != standingThread || deck.OriginThreadID != standingThread || deck.OriginThreadSubject != "" || deck.Blocks[0].ThreadID != standingThread ||
		len(deck.AttachedThreads) != 0 || len(deck.GlobalRemarks) != 0 {
		t.Errorf("the thread of the document shows: %+v", deck)
	}
	if listed, err := service.ListDecks(ctx, agent, standingThread, false, 10); err != nil || len(listed) != 1 || listed[0].OriginThreadSubject != "" || listed[0].Blocks != nil {
		t.Errorf("listed = %+v, %v", listed, err)
	}
	if file, err := service.ReadAttachmentMetadata(ctx, agent, standingThread, pinnedFile); err != nil || file.Name != "plan.png" {
		t.Errorf("a file of the document: %+v, %v", file, err)
	}
	if _, err := service.ReadAttachmentMetadata(ctx, agent, standingThread, pinnedFile+1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another file of its thread: %v, want not found", err)
	}
	if _, err := service.GetDeck(ctx, agent, standingThread, pinnedDocument, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the reading every write starts from: %v, want not found", err)
	}
	stub.readsSource = true
	if deck, _, err := service.GetDeckForRound(ctx, agent, standingThread, pinnedDocument, false, 0); err != nil || deck.OriginThreadSubject != "Private talk" || deck.AccessMode != domain.DeckAccessModeRead {
		t.Errorf("an agent of the source thread: %+v, %v", deck, err)
	}
}

func TestAPinThatIsNotOpenShowsNothing(t *testing.T) {
	ctx, agent := context.Background(), domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 4, SessionID: 5}
	for name, refused := range map[string]func(*domain.CrewPinReading, *domain.Actor){
		"seat left":       func(pin *domain.CrewPinReading, _ *domain.Actor) { pin.Audience.HoldsSeat = false },
		"thread left":     func(pin *domain.CrewPinReading, _ *domain.Actor) { pin.TakesPart = false },
		"crew removed":    func(pin *domain.CrewPinReading, _ *domain.Actor) { pin.IsKept = false },
		"pin removed":     func(pin *domain.CrewPinReading, _ *domain.Actor) { pin.DocumentID = 8 },
		"unread by owner": func(pin *domain.CrewPinReading, _ *domain.Actor) { pin.IsReadByOwner = false },
		"another account": func(_ *domain.CrewPinReading, actor *domain.Actor) { actor.UserID = 2 },
	} {
		service, stub := newCrewPinService()
		actor := agent
		refused(&stub.pin, &actor)
		if _, _, err := service.GetDeckForRound(ctx, actor, standingThread, pinnedDocument, false, 0); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: read = %v, want not found", name, err)
		}
		if listed, err := service.ListDecks(ctx, actor, standingThread, false, 10); err != nil || len(listed) != 0 {
			t.Errorf("%s: listed = %+v, %v", name, listed, err)
		}
		if _, err := service.ReadAttachmentMetadata(ctx, actor, standingThread, pinnedFile); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: file = %v, want not found", name, err)
		}
	}
}
