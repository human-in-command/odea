package content

import (
	"encoding/json"
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

// TestDeckFeedbackActionJSONWireShape pins the answer of a feedback send and of a
// validate, with and without a posted message. The expected strings were
// produced by the map-based encoder before the answer became a typed struct.
func TestDeckFeedbackActionJSONWireShape(t *testing.T) {
	msg := int64(77)
	cases := map[string]struct {
		in   deckFeedbackActionResponse
		want string
	}{
		"send": {
			deckFeedbackActionToJSON("send", 11, 20, &msg, "read", []string{}),
			`{"action":"send","already_sent":false,"comment":"read","document_id":11,"message_id":77,"resuming":true,"state":"open","thread_id":20,"woken":[]}`,
		},
		"validate_without_message": {
			deckFeedbackActionToJSON("validate", 11, 20, nil, "decided", []string{"agent-a", "agent-b"}),
			`{"action":"validate","already_sent":true,"comment":"decided","document_id":11,"message_id":null,"resuming":false,"state":"filed","thread_id":20,"woken":["agent-a","agent-b"]}`,
		},
		"validate_with_message": {
			deckFeedbackActionToJSON("validate", 11, 20, &msg, "read", []string{}),
			`{"action":"validate","already_sent":false,"comment":"read","document_id":11,"message_id":77,"resuming":false,"state":"filed","thread_id":20,"woken":[]}`,
		},
	}
	for name, c := range cases {
		raw, err := json.Marshal(c.in)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		if string(raw) != c.want {
			t.Errorf("%s: feedback action JSON changed\n got: %s\nwant: %s", name, raw, c.want)
		}
	}
}

// TestBuildDeckFeedbackMessage pins the thread message and the event data of a
// feedback send, with remarks and without. The expected values follow what the
// handler built inline before the message was split out.
func TestBuildDeckFeedbackMessage(t *testing.T) {
	deck := domain.Deck{ID: 5, ThreadID: 20, Title: "Plan", Nature: "read"}
	content, data := buildDeckFeedbackMessage(20, deck, "Louis", []domain.BlockRemark{{ID: 1, Body: "Seule"}}, false)
	wantContent := "Louis sent feedback on \"Plan\" (1 remark) — odea deck read 20 5\n- **Remarks (1)**:\n  - Global: Seule"
	if content != wantContent {
		t.Errorf("content changed\n got: %q\nwant: %q", content, wantContent)
	}
	want := domain.DocumentEvent{
		Actor: domain.HumanEventActor("Louis"), Deck: true, Detail: "- **Remarks (1)**:\n  - Global: Seule", DocumentID: 5,
		Feedback: true, Round: 1, Summary: "1 remark", Remarks: 1, ThreadID: 20, Title: "Plan",
	}
	if !reflect.DeepEqual(data, want) {
		t.Errorf("event changed\n got: %+v\nwant: %+v", data, want)
	}

	content, data = buildDeckFeedbackMessage(20, domain.Deck{ID: 5, Title: "Plan", Round: 3}, "Louis", nil, false)
	if want := "Louis sent feedback on \"Plan\" — odea deck read 20 5"; content != want {
		t.Errorf("empty content changed\n got: %q\nwant: %q", content, want)
	}
	want = domain.DocumentEvent{
		Actor: domain.HumanEventActor("Louis"), Deck: true, DocumentID: 5, Feedback: true, Round: 3, ThreadID: 20, Title: "Plan",
	}
	if !reflect.DeepEqual(data, want) {
		t.Errorf("empty event changed\n got: %+v\nwant: %+v", data, want)
	}
}

// #1915: a feedback sent while a draft round 3 is open closes round 2, so its message
// dates round 2 and not the draft; a feedback on a ready round dates that round.
func TestBuildDeckFeedbackMessageDatesClosedRound(t *testing.T) {
	cases := map[string]struct {
		deck domain.Deck
		want int
	}{
		"draft round 3 closes round 2":    {domain.Deck{ID: 5, Title: "Plan", State: "draft", Round: 3}, 2},
		"draft round 1 closes round 1":    {domain.Deck{ID: 5, Title: "Plan", State: "draft", Round: 1}, 1},
		"ready round 3 closes round 3":    {domain.Deck{ID: 5, Title: "Plan", State: "ready", Round: 3}, 3},
		"reviewed round 2 closes round 2": {domain.Deck{ID: 5, Title: "Plan", State: "reviewed", Round: 2}, 2},
	}
	for name, c := range cases {
		_, data := buildDeckFeedbackMessage(20, c.deck, "Louis", nil, false)
		if data.Round != c.want {
			t.Errorf("%s: feedback Round = %d, want %d", name, data.Round, c.want)
		}
	}
}

// #1915: a review exit closes the same round as a feedback, its message dates that round.
func TestBuildDeckReviewExitMessageDatesClosedRound(t *testing.T) {
	deck := domain.Deck{ID: 5, Title: "Plan", Nature: string(domain.DeckNatureDecide), State: "draft", Round: 3}
	left := []domain.BlockRemark{{ID: 1, Body: "Left"}}
	_, data, emit := BuildDeckReviewExitMessage(20, deck, "Louis", left)
	if !emit || data.Round != 2 {
		t.Errorf("draft round 3 exit: emit=%v Round=%d, want emit and Round 2", emit, data.Round)
	}
	deck.State, deck.Round = "ready", 3
	_, data, _ = BuildDeckReviewExitMessage(20, deck, "Louis", left)
	if data.Round != 3 {
		t.Errorf("ready round 3 exit: Round=%d, want 3", data.Round)
	}
	if _, _, emit := BuildDeckReviewExitMessage(20, deck, "Louis", nil); emit {
		t.Error("filing without a remark posts no thread message")
	}
}
