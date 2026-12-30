package content

import (
	"context"
	"testing"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type prepReadStateStub struct {
	contentports.DeckReadStateRepository
	read  contentports.DeckReadState
	found bool
}

func (s prepReadStateStub) GetDeckReadState(_ context.Context, _, _ int64) (contentports.DeckReadState, bool, error) {
	return s.read, s.found, nil
}

func TestDeckPreparationForUIAndChangedAtStamping(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 14, 40, 0, 0, time.UTC)
	readyAt := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	editedAt := time.Date(2026, 12, 30, 14, 32, 0, 0, time.UTC)
	seenBefore := time.Date(2026, 12, 30, 14, 15, 0, 0, time.UTC)
	seenAfter := time.Date(2026, 12, 30, 14, 35, 0, 0, time.UTC)
	announced := readyAt

	handler := NewHandler(Deps{Clock: ports.NewFakeClock(now)})

	// Preparation on first draft vs next version vs delivered vs agents.
	draft := domain.Deck{
		ID: 1, State: "draft", Round: 1, Audience: "human", OwnerAgent: 10,
		Blocks: []domain.Block{
			{ID: 101, Type: "text", CreatedBy: 10, UpdatedBy: 10},
			{ID: 102, Type: "text", CreatedBy: 11, UpdatedBy: 11, Claim: domain.PanelClaim{AnnouncedAt: &announced}},
		},
	}
	if prep := handler.deckPreparationForUI(draft); prep == nil || prep.Version != 1 || prep.WrittenPanels != 1 || prep.TotalPanels != 2 || prep.Agents != 2 {
		t.Fatalf("first draft preparation = %+v", prep)
	}
	next := draft
	next.Round = 2
	if prep := handler.deckPreparationForUI(next); prep == nil || prep.Version != 2 {
		t.Fatalf("next version preparation = %+v", prep)
	}
	delivered := draft
	delivered.State = "ready"
	if prep := handler.deckPreparationForUI(delivered); prep != nil {
		t.Fatalf("delivered preparation = %+v, want nil", prep)
	}
	agents := draft
	agents.Audience = "agents"
	if prep := handler.deckPreparationForUI(agents); prep != nil {
		t.Fatalf("agents preparation = %+v, want nil", prep)
	}

	// ChangedAt stamping on a delivered human doc edited by an agent before seen_at catches up.
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	deck := domain.Deck{
		ID: 2, State: "ready", Round: 1, Audience: "human", ReadyAt: &readyAt,
		Blocks: []domain.Block{
			{ID: 201, Type: "text", UpdatedAt: editedAt, UpdatedByActor: domain.ActorIdentity{AgentType: "claude"}},
			{ID: 202, Type: "text", UpdatedAt: editedAt, UpdatedByActor: domain.ActorIdentity{AgentType: "human"}},
			{ID: 203, Type: "text", UpdatedAt: readyAt, UpdatedByActor: domain.ActorIdentity{AgentType: "claude"}},
		},
	}
	makeDetail := func() deckDetailResponse {
		blks := []apiv3.BlockResponse{{ID: 201}, {ID: 202}, {ID: 203}}
		return deckDetailResponse{DeckResponse: DeckResponse{ID: 2, Blocks: &blks}}
	}

	svcBefore := contentapp.NewService(nil, contentapp.Stores{DeckReads: prepReadStateStub{read: contentports.DeckReadState{SeenAt: &seenBefore}, found: true}}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
	hBefore := NewHandler(Deps{Clock: ports.NewFakeClock(now), DBReady: true, Content: svcBefore})
	detailBefore := makeDetail()
	hBefore.stampBlockChangedBeforeAnswer(context.Background(), operator, deck, &detailBefore)
	blks := *detailBefore.Blocks
	if blks[0].ChangedAt == nil || *blks[0].ChangedAt != editedAt.Format(time.RFC3339Nano) {
		t.Fatalf("block 201 changed_at = %v, want %s", blks[0].ChangedAt, editedAt.Format(time.RFC3339Nano))
	}
	if blks[1].ChangedAt != nil || blks[2].ChangedAt != nil {
		t.Fatalf("blocks 202/203 must not have changed_at: %v / %v", blks[1].ChangedAt, blks[2].ChangedAt)
	}

	svcAfter := contentapp.NewService(nil, contentapp.Stores{DeckReads: prepReadStateStub{read: contentports.DeckReadState{SeenAt: &seenAfter}, found: true}}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
	hAfter := NewHandler(Deps{Clock: ports.NewFakeClock(now), DBReady: true, Content: svcAfter})
	detailAfter := makeDetail()
	hAfter.stampBlockChangedBeforeAnswer(context.Background(), operator, deck, &detailAfter)
	if (*detailAfter.Blocks)[0].ChangedAt != nil {
		t.Fatalf("block 201 changed_at after seen_at caught up = %v, want nil", (*detailAfter.Blocks)[0].ChangedAt)
	}
}
