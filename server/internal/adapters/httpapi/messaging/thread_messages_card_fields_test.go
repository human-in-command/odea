package messaging

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// A message without card fields serves no key for them, so no response changes
// before a later lot fills the fields.
func TestMessageItemResponseCardFieldsOmittedWhenEmpty(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(messageItemResponse{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"confidences", "project", "stakes"} {
		if _, ok := got[key]; ok {
			t.Errorf("empty message serves %q, want it absent", key)
		}
	}

	project := int64(4)
	raw, err = json.Marshal(messageItemResponse{Confidences: []int{90, 10}, Project: &project, Stakes: apiv3.CardStakesNone})
	if err != nil {
		t.Fatalf("marshal filled: %v", err)
	}
	got = nil
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal filled: %v", err)
	}
	for _, key := range []string{"confidences", "project", "stakes"} {
		if _, ok := got[key]; !ok {
			t.Errorf("filled message omits %q", key)
		}
	}
}

func TestMessageItemOmitsCardAndOptionFieldsWhenDeleted(t *testing.T) {
	t.Parallel()
	createdAt := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	deletedAt := createdAt.Add(time.Minute)
	ownAgentID := int64(11)
	rec := 0
	reason := "removed"
	deletedBy := "person"
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	pageData := &messagesPageData{
		agentsMap: map[int64]httpx.AgentIdentityRow{
			ownAgentID: {AgentID: ownAgentID, Handle: "a@m1", Name: "a", Machine: "m1", AgentType: "claude", Repo: "odea", OwnerUserID: 1},
		},
		sessMap: map[int64]httpx.SessionRuntimeRow{},
		extras: map[int64]messageExtra{
			1: {
				evidence:      []messageEvidenceJSON{{Command: "ls", Host: "m1"}},
				secretLike:    []string{"tok"},
				options:       json.RawMessage(`["yes","no"]`),
				recommended:   &rec,
				confidences:   []int{85, 15},
				stakes:        apiv3.CardStakesNone,
				deletedAt:     &deletedAt,
				deletedBy:     &deletedBy,
				deletedReason: &reason,
			},
			2: {
				evidence:      []messageEvidenceJSON{{Command: "pwd", Host: "m1"}},
				secretLike:    []string{"key"},
				options:       json.RawMessage(`["a","b"]`),
				recommended:   &rec,
				confidences:   []int{90, 10},
				stakes:        apiv3.CardStakesOther,
				deletedAt:     &deletedAt,
				deletedBy:     &deletedBy,
				deletedReason: &reason,
			},
		},
	}

	msgs := []domain.Message{
		{ID: 1, ThreadID: 7, Kind: domain.MessageKindMessage, AuthorAgent: &ownAgentID, Content: "", CreatedAt: createdAt},
		{ID: 2, ThreadID: 7, Kind: domain.MessageKindRequest, AuthorAgent: &ownAgentID, Content: "", CreatedAt: createdAt},
	}
	refs := map[string]string{}
	reactionsMap := map[string][]httpx.ReactionGroupJSON{}

	for _, msg := range msgs {
		item := pageData.item(actor, msg, refs, reactionsMap)
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatalf("marshal msg %d: %v", msg.ID, err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal msg %d: %v", msg.ID, err)
		}
		for _, absentKey := range []string{"confidences", "stakes"} {
			if _, ok := got[absentKey]; ok {
				t.Errorf("msg %d: deleted item serves %q, want absent", msg.ID, absentKey)
			}
		}
		for _, nullKey := range []string{"options", "recommended"} {
			if string(got[nullKey]) != "null" {
				t.Errorf("msg %d: %s = %s, want null", msg.ID, nullKey, got[nullKey])
			}
		}
		for _, emptyArrKey := range []string{"evidence", "secret_like"} {
			if string(got[emptyArrKey]) != "[]" {
				t.Errorf("msg %d: %s = %s, want []", msg.ID, emptyArrKey, got[emptyArrKey])
			}
		}
		if msg.Kind == domain.MessageKindRequest {
			var reqMap map[string]json.RawMessage
			if err := json.Unmarshal(got["request"], &reqMap); err != nil {
				t.Fatalf("unmarshal request %d: %v", msg.ID, err)
			}
			for _, reqKey := range []string{"options", "recommended"} {
				if _, ok := reqMap[reqKey]; ok {
					t.Errorf("msg %d: deleted request serves request.%s, want absent", msg.ID, reqKey)
				}
			}
		}
	}
}
