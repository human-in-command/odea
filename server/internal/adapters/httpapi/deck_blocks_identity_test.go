package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type foreignBuilderIdentities struct{}

func (foreignBuilderIdentities) ListAgentIdentityRows(context.Context, []int64) ([]httpx.AgentIdentityRaw, error) {
	return []httpx.AgentIdentityRaw{
		{AgentID: 99, Name: "builder", Machine: "bench", AgentType: "claude-code", Repo: "forge", Handle: "builder@bench", OwnerUserID: 2},
	}, nil
}

func (foreignBuilderIdentities) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return map[int64]domain.PublicAgentName{99: {Name: "robin-helper", Source: "display_name"}}
}

func (foreignBuilderIdentities) ListSessionRuntimeRows(context.Context, []int64) ([]httpx.SessionRuntimeRaw, error) {
	return nil, nil
}

func (foreignBuilderIdentities) ListSessionListRows(context.Context, []int64) ([]httpx.SessionListRaw, error) {
	return nil, nil
}

func (foreignBuilderIdentities) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

type oneBlockDeckStore struct {
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
}

func (oneBlockDeckStore) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen}, nil
}

func (oneBlockDeckStore) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (oneBlockDeckStore) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	foreign := domain.ActorIdentity{AgentID: 99, Name: "builder", Machine: "bench", Repo: "forge", AgentType: "claude-code"}
	return domain.Deck{ID: 5, ThreadID: 10, Blocks: []domain.Block{
		{ID: 7, Type: "text", Version: 1, Author: foreign, Owner: foreign, UpdatedByActor: foreign},
	}}, nil
}

func (oneBlockDeckStore) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func TestDocumentScreenBlocksNameAgentsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	store := oneBlockDeckStore{}
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	adapter := uiContentAdapter{
		svc:   contentapp.NewService(nil, contentapp.Stores{Threads: store, Decks: store, DeckThreadPolicies: store}, nil, clk, domain.SecretKeyRing{}),
		reads: &httpx.ReadModel{Messaging: foreignBuilderIdentities{}},
	}

	blocks, ok := adapter.GetDeckBlocks(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 5, false)
	if !ok {
		t.Fatal("blocks not served")
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"builder", "bench", "forge"} {
		if strings.Contains(string(raw), address) {
			t.Errorf("answer carries %q, want the public name: %s", address, raw)
		}
	}
}
