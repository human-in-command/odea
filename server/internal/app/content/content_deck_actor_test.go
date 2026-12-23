package content

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type deckActorFake struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	eventData []byte
}

func (f *deckActorFake) GetThreadSummary(context.Context, int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{}, nil
}

func (f *deckActorFake) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 4, nil
}

func (f *deckActorFake) AppendThreadSystemMessage(_ context.Context, _ domain.ThreadSummary, _, _ *int64, _, _ string, eventData json.RawMessage, _ time.Time) (int64, error) {
	f.eventData = eventData
	return 9, nil
}

// A new document event carries its author under the typed English key only.
func TestOperatorDocumentEventHasNoFrenchKey(t *testing.T) {
	fake := &deckActorFake{}
	s := &Service{stores: Stores{Threads: fake, ThreadAgents: fake, ThreadMessages: fake}}
	ctx, now := context.Background(), time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	agentID, sessionID, who, kind, err := s.attachDeckActorIDs(ctx, domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "human" {
		t.Fatalf("actor kind = %q, want human", kind)
	}
	if _, err := s.announceDeckAttachment(ctx, 2, 3, contentports.DeckPolicyInfo{Title: "Plan", OriginThread: domain.ThreadDeckPolicy{ID: 1}}, domain.DeckAccessModeRead, domain.DeckAccessModeRead, agentID, sessionID, who, kind, now, true); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Actor map[string]json.RawMessage `json:"actor"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(fake.eventData, &data) != nil || json.Unmarshal(fake.eventData, &keys) != nil {
		t.Fatalf("event data = %s", fake.eventData)
	}
	if string(data.Actor["kind"]) != `"human"` || string(data.Actor["name"]) != `"owner"` {
		t.Errorf("actor = %s", fake.eventData)
	}
	for _, french := range []string{"par", "qui", "acteur"} {
		if _, ok := keys[french]; ok {
			t.Errorf("French key %q in %s", french, fake.eventData)
		}
	}
}
