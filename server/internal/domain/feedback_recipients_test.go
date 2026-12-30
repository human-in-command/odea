package domain

import (
	"reflect"
	"testing"
	"time"
)

func feedbackSession(id int64) *int64 { return &id }

func TestFeedbackRecipients(t *testing.T) {
	lines := map[int64][]*int64{1: {feedbackSession(10)}, 2: {feedbackSession(20)}, 3: {feedbackSession(30)}, 4: {feedbackSession(41)}, 5: {nil}}
	live := func(agent, session int64) FeedbackAuthor {
		return FeedbackAuthor{AgentID: agent, SessionID: &session, Lines: lines,
			Chain: []SessionChainLink{{SessionID: session, AgentID: agent, Alive: true}}}
	}
	gone := FeedbackAuthor{AgentID: 2, SessionID: feedbackSession(99), Lines: lines,
		Chain: []SessionChainLink{{SessionID: 99, AgentID: 2}}}
	handedOver := FeedbackAuthor{AgentID: 2, SessionID: feedbackSession(40), Lines: lines,
		Chain: []SessionChainLink{{SessionID: 40, AgentID: 2}, {SessionID: 41, AgentID: 4, Alive: true}}}
	asleep := FeedbackAuthor{AgentID: 2, SessionID: feedbackSession(20), Lines: lines,
		Chain: []SessionChainLink{{SessionID: 20, AgentID: 2, Hibernated: true}}}
	recipientsOf := func(pairs ...int64) []FeedbackRecipient {
		var out []FeedbackRecipient
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, FeedbackRecipient{AgentID: pairs[i], SessionID: pairs[i+1]})
		}
		return out
	}
	cases := []struct {
		name    string
		owner   FeedbackAuthor
		panels  map[int64]FeedbackAuthor
		touched []int64
		want    []FeedbackRecipient
	}{
		{"one author keeps the thread", live(1, 10), map[int64]FeedbackAuthor{7: live(1, 10)}, []int64{7}, nil},
		{"owner and the touched author, not the third", live(1, 10), map[int64]FeedbackAuthor{7: live(2, 20), 8: live(3, 30)}, []int64{7}, recipientsOf(1, 10, 2, 20)},
		{"owner also wrote the touched panel", live(1, 10), map[int64]FeedbackAuthor{7: live(1, 10), 8: live(3, 30)}, []int64{7}, recipientsOf(1, 10)},
		{"remark on the whole document", live(1, 10), map[int64]FeedbackAuthor{7: live(2, 20)}, nil, recipientsOf(1, 10)},
		{"successor receives", live(1, 10), map[int64]FeedbackAuthor{7: handedOver}, []int64{7}, recipientsOf(1, 10, 4, 41)},
		{"hibernated author receives", live(1, 10), map[int64]FeedbackAuthor{7: asleep}, []int64{7}, recipientsOf(1, 10, 2, 20)},
		{"whole agent participation", live(1, 10), map[int64]FeedbackAuthor{7: {AgentID: 5, Lines: lines}}, []int64{7}, recipientsOf(1, 10, 5, 0)},
		{"nobody reachable keeps the thread", gone, map[int64]FeedbackAuthor{7: gone, 8: live(3, 30)}, []int64{7}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FeedbackRecipients(tc.owner, tc.panels, tc.touched); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFeedbackTouchedPanels(t *testing.T) {
	sentAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	status := "yes"
	deck := Deck{
		State: string(DeckStateReady), Round: 1,
		Blocks: []Block{
			{ID: 1, Status: &status, UpdatedBy: 9, UpdatedAt: sentAt.Add(time.Hour)},
			{ID: 2, Status: &status, UpdatedBy: 9, UpdatedAt: sentAt.Add(-time.Hour)},
			{ID: 3, Status: &status, UpdatedBy: 4, UpdatedAt: sentAt.Add(time.Hour)},
		},
		Corrections: []Correction{{BlockID: 5}},
		Earlier:     &EarlierAnswers{Choices: []EarlierChoice{{Panel: Block{ID: 6}}}},
	}
	remarks := []BlockRemark{{BlockID: feedbackSession(4)}, {}}
	got := FeedbackTouchedPanels(deck, remarks, []DeckSend{{Round: 1, At: sentAt}}, []int64{9})
	if want := []int64{1, 4, 5, 6}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFeedbackReaches(t *testing.T) {
	list := []FeedbackRecipient{{AgentID: 1, SessionID: 10}, {AgentID: 5}}
	cases := []struct {
		name  string
		list  []FeedbackRecipient
		agent int64
		line  []int64
		want  bool
	}{
		{"older message without a list", nil, 3, []int64{30}, true},
		{"named session", list, 1, []int64{10}, true},
		{"successor of a named session", list, 4, []int64{41, 10}, true},
		{"whole agent", list, 5, []int64{50}, true},
		{"other session", list, 3, []int64{30}, false},
		{"other session of a named agent", list, 1, []int64{11}, false},
	}
	for _, tc := range cases {
		if got := FeedbackReaches(tc.list, tc.agent, tc.line); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFeedbackRecipientsStayInTheEvent(t *testing.T) {
	want := []FeedbackRecipient{{AgentID: 1, SessionID: 10}, {AgentID: 5}}
	event, raw, err := EncodeEventFields(DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", Feedback: true, Recipients: want})
	if err != nil {
		t.Fatal(err)
	}
	if got := FeedbackRecipientsOf(event, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v from %s", got, raw)
	}
	if got := FeedbackRecipientsOf(event, []byte(`{"feedback":true}`)); got != nil {
		t.Fatalf("older event: got %v", got)
	}
}
