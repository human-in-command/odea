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

type deckTurnsStub struct {
	contentports.DeckReadRepository
	contentports.DeckBulkReadRepository
	contentports.DeckReadStateRepository
	contentports.ThreadScopeRepository
	contentports.DeckThreadPolicyRepository

	full     map[int64]domain.Deck
	facts    map[int64]domain.Deck
	versions map[int64]domain.Deck
	sends    map[int64][]domain.DeckSend
	answered map[int64]bool
	filed    map[int64]bool
	member   bool
	calls    map[string]int
}

func (r *deckTurnsStub) inc(name string) { r.calls[name]++ }

func (r *deckTurnsStub) GetDeck(_ context.Context, _, deckID int64, _ bool) (domain.Deck, error) {
	r.inc("Decks.GetDeck")
	return r.full[deckID], nil
}

func (r *deckTurnsStub) ListDecks(context.Context, int64, bool, int) ([]domain.Deck, error) {
	r.inc("Decks.ListDecks")
	return nil, nil
}

func (r *deckTurnsStub) GetDeckForRound(context.Context, int64, int64, bool, int) (domain.Deck, []domain.DeckRoundSummary, error) {
	r.inc("Decks.GetDeckForRound")
	return domain.Deck{}, nil, domain.ErrNotFound
}

func (r *deckTurnsStub) AnsweredDecks(_ context.Context, ids []int64) (map[int64]bool, error) {
	r.inc("Decks.AnsweredDecks")
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = r.answered[id]
	}
	return out, nil
}

func (r *deckTurnsStub) ListDeckTurnFacts(_ context.Context, ids []int64) (map[int64]domain.Deck, error) {
	r.inc("DeckBulk.ListDeckTurnFacts")
	out := make(map[int64]domain.Deck, len(ids))
	for _, id := range ids {
		if fact, ok := r.facts[id]; ok {
			out[id] = fact
		}
	}
	return out, nil
}

func (r *deckTurnsStub) ListVersionsRead(_ context.Context, rounds map[int64]int) (map[int64]domain.Deck, error) {
	r.inc("DeckBulk.ListVersionsRead")
	out := make(map[int64]domain.Deck, len(rounds))
	for id := range rounds {
		if version, ok := r.versions[id]; ok {
			out[id] = version
		}
	}
	return out, nil
}

func (r *deckTurnsStub) ListDeckSends(_ context.Context, ids []int64) (map[int64][]domain.DeckSend, error) {
	r.inc("DeckBulk.ListDeckSends")
	out := make(map[int64][]domain.DeckSend, len(ids))
	for _, id := range ids {
		out[id] = r.sends[id]
	}
	return out, nil
}

func (r *deckTurnsStub) ListDeckPreparationBlocks(_ context.Context, _ []int64) (map[int64][]domain.Block, error) {
	return map[int64][]domain.Block{}, nil
}

func (r *deckTurnsStub) GetDeckReadState(_ context.Context, _, deckID int64) (contentports.DeckReadState, bool, error) {
	r.inc("DeckReads.GetDeckReadState")
	if !r.filed[deckID] {
		return contentports.DeckReadState{}, false, nil
	}
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	return contentports.DeckReadState{FiledAt: &at}, true, nil
}

func (r *deckTurnsStub) ListDeckReadStates(_ context.Context, _ int64, ids []int64) (map[int64]contentports.DeckReadState, error) {
	r.inc("DeckReads.ListDeckReadStates")
	out := make(map[int64]contentports.DeckReadState, len(ids))
	for _, id := range ids {
		if r.filed[id] {
			at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
			out[id] = contentports.DeckReadState{FiledAt: &at}
		}
	}
	return out, nil
}

func (r *deckTurnsStub) RecordDeckVisit(context.Context, int64, int64, int64, time.Time) (bool, error) {
	return true, nil
}

func (r *deckTurnsStub) LoadDeckBlockStats(context.Context, []int64) (map[int64]contentports.DeckBlockStats, error) {
	return map[int64]contentports.DeckBlockStats{}, nil
}

func (r *deckTurnsStub) CountDeckRemarks(context.Context, []int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}

func (r *deckTurnsStub) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	r.inc("Threads.GetThreadSummary")
	return domain.ThreadSummary{ID: threadID, Subject: "Test"}, nil
}

func (r *deckTurnsStub) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	r.inc("Threads.IsUserThreadMember")
	return r.member, nil
}

func (r *deckTurnsStub) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	r.inc("DeckThreadPolicies.GetThreadDeckPolicy")
	return domain.ThreadDeckPolicy{}, nil
}

func newDeckTurnsService(stub *deckTurnsStub) *Service {
	return NewService(nil, Stores{
		Threads:            stub,
		Decks:              stub,
		DeckBulk:           stub,
		DeckReads:          stub,
		DeckThreadPolicies: stub,
	}, nil, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
}

func deckTurnsChoices() []domain.DeckChoice { return []domain.DeckChoice{{Key: "a", Label: "A"}} }

func humanOpenRemark(deckID, blockID int64) domain.BlockRemark {
	rm := domain.BlockRemark{
		ID: 900 + deckID, DeckID: deckID, ThreadID: 10, Round: 1,
		Author: domain.ActorIdentity{AgentType: "human"},
	}
	if blockID > 0 {
		rm.BlockID = &blockID
	}
	return rm
}

// deckTurnsCases builds one deck per turn shape of #2350: the list rows, the bulk
// facts and the full decks the single-deck path reads describe the same panels.
func deckTurnsCases() (decks []domain.Deck, stub *deckTurnsStub, filed, answered map[int64]bool, want map[int64]domain.DeckTurn) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	archived := now
	stub = &deckTurnsStub{
		full: map[int64]domain.Deck{}, facts: map[int64]domain.Deck{},
		versions: map[int64]domain.Deck{}, sends: map[int64][]domain.DeckSend{},
		answered: map[int64]bool{}, filed: map[int64]bool{}, member: true, calls: map[string]int{},
	}
	kept := string(domain.BlockDecisionKept)
	asks := func(id, block int64) domain.Block {
		return domain.Block{ID: block, DeckID: id, Type: "text", Choices: deckTurnsChoices()}
	}
	add := func(dk domain.Deck, blocks []domain.Block, global []domain.BlockRemark, turn domain.DeckTurn) {
		decks = append(decks, dk)
		stub.facts[dk.ID] = domain.Deck{ID: dk.ID, Blocks: blocks, GlobalRemarks: global}
		full := dk
		full.Blocks, full.GlobalRemarks = blocks, global
		stub.full[dk.ID] = full
		want[dk.ID] = turn
	}
	want = map[int64]domain.DeckTurn{}
	add(domain.Deck{ID: 1, ThreadID: 10, State: "draft", Round: 1, Audience: "human"},
		[]domain.Block{asks(1, 11)}, nil, domain.DeckTurnNone)
	add(domain.Deck{ID: 2, ThreadID: 10, State: "draft", Round: 2, Audience: "human"},
		nil, nil, domain.DeckTurnHuman)
	stub.versions[2] = domain.Deck{ID: 2, Blocks: []domain.Block{asks(2, 21)}}
	add(domain.Deck{ID: 3, ThreadID: 10, State: "draft", Round: 2, Audience: "human"},
		nil, []domain.BlockRemark{humanOpenRemark(3, 0)}, domain.DeckTurnAgent)
	stub.versions[3] = domain.Deck{ID: 3, Blocks: []domain.Block{asks(3, 31)}}
	add(domain.Deck{ID: 4, ThreadID: 10, State: "ready", Round: 1, Audience: "human"},
		[]domain.Block{asks(4, 41)}, nil, domain.DeckTurnHuman)
	add(domain.Deck{ID: 5, ThreadID: 10, State: "ready", Round: 1, Audience: "human"},
		[]domain.Block{{ID: 51, DeckID: 5, Type: "text", Choices: deckTurnsChoices(), Status: &kept}, asks(5, 52)},
		nil, domain.DeckTurnHuman)
	open := asks(6, 62)
	open.Remarks = []domain.BlockRemark{humanOpenRemark(6, 62)}
	add(domain.Deck{ID: 6, ThreadID: 10, State: "reviewed", Round: 1, Audience: "human"},
		[]domain.Block{{ID: 61, DeckID: 6, Type: "text", Choices: deckTurnsChoices(), Status: &kept}, open},
		nil, domain.DeckTurnAgent)
	add(domain.Deck{ID: 7, ThreadID: 10, State: "reviewed", Round: 1, Audience: "human"},
		[]domain.Block{{ID: 71, DeckID: 7, Type: "text", Choices: deckTurnsChoices(), Status: &kept}},
		nil, domain.DeckTurnNone)
	add(domain.Deck{ID: 8, ThreadID: 10, State: "ready", Round: 1, Audience: "human"},
		[]domain.Block{asks(8, 81)}, nil, domain.DeckTurnNone)
	add(domain.Deck{ID: 9, ThreadID: 10, State: "ready", Round: 1, Audience: "human", ArchivedAt: &archived},
		[]domain.Block{asks(9, 91)}, nil, domain.DeckTurnNone)
	add(domain.Deck{ID: 10, ThreadID: 10, State: "ready", Round: 1, Audience: "agents"},
		[]domain.Block{asks(10, 101)}, nil, domain.DeckTurnNone)
	quiet := domain.Block{ID: 111, DeckID: 11, Type: "text", Choices: deckTurnsChoices(), Status: &kept, RecordedAt: 1}
	add(domain.Deck{ID: 11, ThreadID: 10, State: "ready", Round: 2, Audience: "human"},
		[]domain.Block{quiet, asks(11, 112)}, nil, domain.DeckTurnHuman)
	stub.versions[11] = domain.Deck{ID: 11, Blocks: []domain.Block{quiet}}
	stub.sends[11] = []domain.DeckSend{{Round: 1, At: now}}
	filed = map[int64]bool{8: true}
	stub.filed[8] = true
	answered = map[int64]bool{3: true}
	stub.answered[3] = true
	return decks, stub, filed, answered, want
}

func TestDeckTurnsBulkMatchesSingleDeckTurn(t *testing.T) {
	t.Parallel()
	decks, stub, filed, answered, want := deckTurnsCases()
	svc := newDeckTurnsService(stub)
	turns, err := svc.DeckTurns(context.Background(), decks, filed, nil, answered)
	if err != nil {
		t.Fatal(err)
	}
	for _, dk := range decks {
		if turns[dk.ID] != want[dk.ID] {
			t.Errorf("deck %d (%s round %d): bulk turn %q, want %q", dk.ID, dk.State, dk.Round, turns[dk.ID], want[dk.ID])
		}
	}
	if got := stub.calls["DeckBulk.ListDeckTurnFacts"]; got != 1 {
		t.Errorf("bulk facts read %d times, want 1", got)
	}
	if got := stub.calls["DeckReads.GetDeckReadState"]; got != 0 {
		t.Errorf("bulk turn read the filed state %d times, want 0 (already loaded)", got)
	}
	if got := stub.calls["Decks.GetDeck"]; got != 0 {
		t.Errorf("bulk turn read decks one by one %d times, want 0", got)
	}

	_, single, _, _, _ := deckTurnsCases()
	singleSvc := newDeckTurnsService(single)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	for _, dk := range decks {
		turn, err := singleSvc.DeckTurn(context.Background(), actor, 10, dk, false)
		if err != nil {
			t.Fatal(err)
		}
		if turn != turns[dk.ID] {
			t.Errorf("deck %d: single turn %q, bulk turn %q", dk.ID, turn, turns[dk.ID])
		}
	}
}

func TestDeckTurnsQueryCountDoesNotGrowWithDecks(t *testing.T) {
	t.Parallel()
	build := func(n int) ([]domain.Deck, *deckTurnsStub) {
		stub := &deckTurnsStub{
			full: map[int64]domain.Deck{}, facts: map[int64]domain.Deck{},
			versions: map[int64]domain.Deck{}, sends: map[int64][]domain.DeckSend{},
			answered: map[int64]bool{}, filed: map[int64]bool{}, member: true, calls: map[string]int{},
		}
		now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
		decks := make([]domain.Deck, 0, n)
		for i := 1; i <= n; i++ {
			id := int64(i)
			asks := domain.Block{ID: id*10 + 1, DeckID: id, Type: "text", Choices: deckTurnsChoices()}
			switch i % 3 {
			case 0:
				decks = append(decks, domain.Deck{ID: id, ThreadID: 10, State: "draft", Round: 2, Audience: "human"})
				stub.versions[id] = domain.Deck{ID: id, Blocks: []domain.Block{asks}}
			case 1:
				decks = append(decks, domain.Deck{ID: id, ThreadID: 10, State: "ready", Round: 1, Audience: "human"})
				stub.facts[id] = domain.Deck{ID: id, Blocks: []domain.Block{asks}}
			default:
				decks = append(decks, domain.Deck{ID: id, ThreadID: 10, State: "ready", Round: 2, Audience: "human"})
				quiet := domain.Block{ID: id*10 + 1, DeckID: id, Type: "text", Choices: deckTurnsChoices(), RecordedAt: 1}
				stub.facts[id] = domain.Deck{ID: id, Blocks: []domain.Block{quiet, asks}}
				stub.versions[id] = domain.Deck{ID: id, Blocks: []domain.Block{quiet}}
				stub.sends[id] = []domain.DeckSend{{Round: 1, At: now}}
			}
		}
		return decks, stub
	}
	counts := map[int]map[string]int{}
	for _, n := range []int{3, 200, 201} {
		decks, stub := build(n)
		if _, err := newDeckTurnsService(stub).DeckTurns(context.Background(), decks, nil, nil, map[int64]bool{}); err != nil {
			t.Fatal(err)
		}
		t.Logf("n=%d repository calls: %v", n, stub.calls)
		counts[n] = stub.calls
	}
	for name, c := range counts[3] {
		if counts[200][name] != c || counts[201][name] != c {
			t.Errorf("%s: %d calls for 3 decks, %d for 200, %d for 201", name, c, counts[200][name], counts[201][name])
		}
	}
	for name := range counts[200] {
		if _, ok := counts[3][name]; !ok {
			t.Errorf("%s appears only at 200 decks", name)
		}
	}
}

func TestListDecksRefusesWithoutLoadingTurns(t *testing.T) {
	t.Parallel()
	_, stub, _, _, _ := deckTurnsCases()
	stub.member = false
	_, err := newDeckTurnsService(stub).ListDecks(
		context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, false, 20)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Status != 404 {
		t.Fatalf("want the thread refusal (404), got %v", err)
	}
	if got := stub.calls["Decks.ListDecks"] + stub.calls["DeckBulk.ListDeckTurnFacts"]; got != 0 {
		t.Fatalf("a refused list still read %d decks/facts", got)
	}
}
