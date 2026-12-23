package content_test

import (
	"encoding/json"
	"testing"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/domain"
)

func TestSrvAnyBatch4DocumentsWireParity(t *testing.T) {
	t.Parallel()

	t.Run("deckInboxPageJSON next_cursor null and string", func(t *testing.T) {
		cursor := "o25"
		got, err := json.Marshal([]uihttp.DeckInboxPageJSON{
			{Items: []uihttp.DeckInboxItemJSON{}, Total: 0, HasMore: false, NextCursor: nil},
			{Items: []uihttp.DeckInboxItemJSON{}, Total: 30, HasMore: true, NextCursor: &cursor},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `[{"items":[],"total":0,"has_more":false,"next_cursor":null,"counts":{"for_me":0,"to_decide":0,"notes":0,"filed":0,"archived":0,"new":0}},{"items":[],"total":30,"has_more":true,"next_cursor":"o25","counts":{"for_me":0,"to_decide":0,"notes":0,"filed":0,"archived":0,"new":0}}]`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("contenthttp.ProposalToJSON and contenthttp.ProposalDetailToJSON secret_like and enums", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		p := domain.BlockProposal{
			ID:          1,
			BlockID:     2,
			DeckID:      3,
			ThreadID:    4,
			Operation:   domain.ProposalOperationEdit,
			VersionBase: 1,
			State:       domain.ProposalStateOpen,
			Author:      domain.ActorIdentity{Name: "alice", Machine: "m1"},
			At:          ts,
		}
		gotResp, err := json.Marshal(contenthttp.ProposalToJSON(p).SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotResp) != "[]" {
			t.Fatalf("proposal secret_like = %s, want []", gotResp)
		}
		gotDetail, err := json.Marshal(contenthttp.ProposalDetailToJSON(p, 1, nil, nil).SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotDetail) != "[]" {
			t.Fatalf("proposal detail secret_like = %s, want []", gotDetail)
		}
		nonEmpty := contenthttp.ProposalResponse{SecretLike: []string{"clef-a", "clef b"}}
		gotNonEmpty, err := json.Marshal(nonEmpty.SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotNonEmpty) != `["clef-a","clef b"]` {
			t.Fatalf("proposal secret_like = %s, want [\"clef-a\",\"clef b\"]", gotNonEmpty)
		}
	})
}
