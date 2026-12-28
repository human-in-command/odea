package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// #1900: a remark takes the round the human reads: the last delivered round while a
// later round is a draft, the deck's round otherwise.
func TestRemarkTakesTheRoundRead(t *testing.T) {
	cases := []struct {
		name  string
		state string
		round int
		want  int
	}{
		{"draft at a later round", "draft", 3, 2},
		{"first draft", "draft", 1, 1},
		{"ready round", "ready", 3, 3},
		{"reviewed round", "reviewed", 3, 3},
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range cases {
		repo := &contentRemarksStubRepo{
			deck:          domain.Deck{ID: 9, ThreadID: 10, State: c.state, Round: c.round},
			insertedID:    42,
			agentIdentity: domain.ActorIdentity{AgentID: 77, Name: "louis"},
		}
		svc := newRemarksTestService(nil, repo, ports.NewFakeClock(now))

		blockRound, err := svc.remarkRound(context.Background(), 10, domain.Block{DeckID: 9, Round: 1}, nil)
		if err != nil || blockRound != c.want {
			t.Fatalf("%s: block remark round = %d (err %v), want %d", c.name, blockRound, err, c.want)
		}

		if _, err := svc.AddDeckGlobalRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 9, 10, "note", nil, nil); err != nil {
			t.Fatalf("%s: unexpected AddDeckGlobalRemark error: %v", c.name, err)
		}
		if repo.insertedReadRound != c.want {
			t.Fatalf("%s: global remark round = %d, want %d", c.name, repo.insertedReadRound, c.want)
		}
	}
}

// A deck with no recorded round keeps the block's round, as before the fix.
func TestRemarkRoundWithoutDeckRoundKeepsBlockRound(t *testing.T) {
	repo := &contentRemarksStubRepo{deck: domain.Deck{ID: 9, ThreadID: 10, State: "draft"}}
	svc := newRemarksTestService(nil, repo, ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)))

	got, err := svc.remarkRound(context.Background(), 10, domain.Block{DeckID: 9, Round: 4}, nil)
	if err != nil || got != 4 {
		t.Fatalf("block remark round = %d (err %v), want 4", got, err)
	}
}
