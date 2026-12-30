package content

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type twoOwnerIdentities struct{}

func (twoOwnerIdentities) ListAgentIdentityRows(context.Context, []int64) ([]httpx.AgentIdentityRaw, error) {
	return []httpx.AgentIdentityRaw{
		{AgentID: 10, Name: "scribe", Machine: "desk", AgentType: "claude-code", Repo: "notes", Handle: "scribe@desk", OwnerUserID: 1},
		{AgentID: 99, Name: "builder", Machine: "bench", AgentType: "claude-code", Repo: "forge", Handle: "builder@bench", OwnerUserID: 2, OwnerDisplayName: "Robin"},
	}, nil
}

func (twoOwnerIdentities) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return map[int64]domain.PublicAgentName{99: {Name: "robin-helper", Source: "display_name", Owner: "Robin"}}
}

func (twoOwnerIdentities) ListSessionRuntimeRows(context.Context, []int64) ([]httpx.SessionRuntimeRaw, error) {
	return nil, nil
}

func (twoOwnerIdentities) ListSessionListRows(context.Context, []int64) ([]httpx.SessionListRaw, error) {
	return nil, nil
}

func (twoOwnerIdentities) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

func authoredBy(agentID int64, name, machine, repo string) domain.ActorIdentity {
	return domain.ActorIdentity{AgentID: agentID, Name: name, Machine: machine, Repo: repo, AgentType: "claude-code"}
}

func twoOwnerBlock() domain.Block {
	foreign := authoredBy(99, "builder", "bench", "forge")
	return domain.Block{ID: 7, DeckID: 5, ThreadID: 10, Type: "text", Version: 1, Author: foreign, Owner: foreign, UpdatedByActor: authoredBy(10, "scribe", "desk", "notes")}
}

type twoOwnerStore struct {
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.BlockReadRepository
	contentports.BlockCoreRepository
}

func (twoOwnerStore) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen}, nil
}

func (twoOwnerStore) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (twoOwnerStore) ListDecks(context.Context, int64, bool, int) ([]domain.Deck, error) {
	return nil, nil
}

func (twoOwnerStore) GetBlockView(context.Context, int64, int64) (domain.Block, error) {
	return twoOwnerBlock(), nil
}

func (twoOwnerStore) GetBlockDetail(context.Context, int64, int64) (domain.Block, error) {
	return twoOwnerBlock(), nil
}

func (twoOwnerStore) ListBlockVersions(context.Context, int64) ([]domain.BlockVersion, error) {
	return []domain.BlockVersion{{Version: 1, Author: authoredBy(99, "builder", "bench", "forge")}}, nil
}

func twoOwnerHandler() *Handler {
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	store := twoOwnerStore{}
	return NewHandler(Deps{
		Clock:  clk,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Reads:  &httpx.ReadModel{Messaging: twoOwnerIdentities{}},
		Content: contentapp.NewService(nil, contentapp.Stores{
			Threads: store, Decks: store, DeckThreadPolicies: store, BlockReads: store, Blocks: store,
		}, nil, clk, domain.SecretKeyRing{}),
	})
}

var otherOwnerReader = domain.Actor{Kind: domain.ActorOperator, UserID: 1}

func assertAlignedIdentities(t *testing.T, payload any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, address := range []string{"builder", "bench", "forge"} {
		if strings.Contains(got, address) {
			t.Errorf("answer carries %q, want the public name: %s", address, got)
		}
	}
	if !strings.Contains(got, "robin-helper") {
		t.Errorf("public name missing: %s", got)
	}
}

func TestDeckAnswerNamesBlockAgentsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	foreign := authoredBy(99, "builder", "bench", "forge")
	deck := domain.Deck{ID: 5, ThreadID: 10, ArchivedAt: new(time.Time), Owner: foreign, Blocks: []domain.Block{twoOwnerBlock()}}

	out, err := twoOwnerHandler().deckResponse(context.Background(), otherOwnerReader, 10, deck, true)
	if err != nil {
		t.Fatal(err)
	}
	assertAlignedIdentities(t, out)
	if by := (*out.Blocks)[0].ModifiedBy; by.Name != "scribe" || by.Machine == nil || *by.Machine != "desk" {
		t.Errorf("the reader's own agent changed: %+v", by)
	}
}

func TestBlockAnswerNamesBlockAgentsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	out, err := twoOwnerHandler().loadBlockJSON(context.Background(), otherOwnerReader, 10, 7)
	if err != nil {
		t.Fatal(err)
	}
	assertAlignedIdentities(t, out)
}

func TestBlockHistoryNamesAuthorsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("thread_id", "10")
	req.SetPathValue("block_id", "7")
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, otherOwnerReader))
	rec := httptest.NewRecorder()

	twoOwnerHandler().handleListBlockVersions(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Versions json.RawMessage `json:"versions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	assertAlignedIdentities(t, body.Versions)
}
