package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func refusalCode(err error) string {
	var ref *Refusal
	if errors.As(err, &ref) {
		return string(ref.Code)
	}
	return ""
}

func TestValidateQuestionAnswerMode(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		raw       string
		announce  bool
		humans    int
		want      apiv3.QuestionAnswerMode
		wantError bool
	}{
		{"", false, 0, apiv3.QuestionAnswerModeAny, false},
		{"any", false, 0, apiv3.QuestionAnswerModeAny, false},
		{"each", false, 1, apiv3.QuestionAnswerModeEach, false},
		{"all", false, 2, "", true},
		{"each", true, 2, "", true},
		{"each", false, 0, "", true},
	} {
		got, err := ValidateQuestionAnswerMode(c.raw, c.announce, c.humans)
		if got != c.want || (err != nil) != c.wantError {
			t.Errorf("%+v: got %q %v", c, got, err)
		}
	}
}

func questionFacts(mode apiv3.QuestionAnswerMode) QuestionAnswerFacts {
	userID := int64(7)
	return QuestionAnswerFacts{
		RequestID: 12, ActorKind: ActorOperator, ActorUserID: userID,
		MessageKind: MessageKindRequest, ThreadState: ThreadStateOpen, AnswerMode: mode,
		Recipient: &QuestionRecipientFact{AgentID: 3, UserID: &userID, AgentType: "human"},
	}
}

func TestEvaluateQuestionWhoMayAct(t *testing.T) {
	t.Parallel()
	answeredAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	other := int64(8)
	cases := map[string]struct {
		change func(*QuestionAnswerFacts)
		want   string
	}{
		"addressed":   {func(*QuestionAnswerFacts) {}, ""},
		"no row":      {func(f *QuestionAnswerFacts) { f.Recipient = nil }, string(apiv3.CodeNotRecipient)},
		"other user":  {func(f *QuestionAnswerFacts) { f.Recipient.UserID = &other }, string(apiv3.CodeNotRecipient)},
		"agent row":   {func(f *QuestionAnswerFacts) { f.Recipient.AgentType = "claude-code" }, string(apiv3.CodeNotRecipient)},
		"left thread": {func(f *QuestionAnswerFacts) { f.Recipient.LeftAt = &answeredAt }, string(apiv3.CodeNotRecipient)},
		"session":     {func(f *QuestionAnswerFacts) { f.ActorKind = ActorSession }, string(apiv3.CodeAccessDenied)},
		"settled":     {func(f *QuestionAnswerFacts) { f.MessageAnsweredAt = &answeredAt }, string(apiv3.CodeAlreadyResolved)},
		"withdrawn":   {func(f *QuestionAnswerFacts) { f.MessageWithdrawnAt = &answeredAt }, string(apiv3.CodeAlreadyResolved)},
		"own answer":  {func(f *QuestionAnswerFacts) { f.Recipient.AnsweredAt = &answeredAt }, string(apiv3.CodeAlreadyResolved)},
		"own close":   {func(f *QuestionAnswerFacts) { f.Recipient.DoneAt = &answeredAt }, string(apiv3.CodeAlreadyResolved)},
	}
	for name, c := range cases {
		for verb, evaluate := range map[string]func(QuestionAnswerFacts) error{
			"answer": EvaluateQuestionAnswer, "close": EvaluateQuestionClose, "remind": EvaluateQuestionRemind,
		} {
			for _, mode := range []apiv3.QuestionAnswerMode{apiv3.QuestionAnswerModeAny, apiv3.QuestionAnswerModeEach} {
				facts := questionFacts(mode)
				c.change(&facts)
				err := evaluate(facts)
				if got := refusalCode(err); got != c.want || (err == nil) != (c.want == "") {
					t.Errorf("%s %s %s: %v", name, verb, mode, err)
				}
			}
		}
	}
	closedFacts := questionFacts(apiv3.QuestionAnswerModeEach)
	closedFacts.Recipient.DoneAt = &answeredAt
	if err := EvaluateQuestionAnswer(closedFacts); err == nil || !strings.Contains(err.Error(), "already closed") {
		t.Errorf("closed each question should say already closed: %v", err)
	}
	answeredFacts := questionFacts(apiv3.QuestionAnswerModeEach)
	answeredFacts.Recipient.AnsweredAt = &answeredAt
	if err := EvaluateQuestionAnswer(answeredFacts); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Errorf("answered each question should say already answered: %v", err)
	}
}

func TestBuildQuestionAnswerState(t *testing.T) {
	t.Parallel()
	answeredAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	userA, userB := int64(1), int64(2)
	personA := QuestionRecipientFact{AgentID: 11, UserID: &userA, AgentName: "a", DisplayName: "Person A", AgentType: "human"}
	personB := QuestionRecipientFact{AgentID: 12, UserID: &userB, AgentName: "b", AgentType: "human"}
	answered := personA
	answered.AnsweredAt, answered.AnswerText = &answeredAt, "yes"
	gone := personB
	gone.LeftAt = &answeredAt
	agent := QuestionRecipientFact{AgentID: 13, AgentName: "bot", AgentType: "claude-code"}
	build := func(mode apiv3.QuestionAnswerMode, messageAt *time.Time, recipients ...QuestionRecipientFact) *apiv3.QuestionAnswerState {
		return BuildQuestionAnswerState(mode, messageAt, nil, nil, "", false, true, recipients)
	}
	check := func(name string, state *apiv3.QuestionAnswerState, settled bool, answeredCount, expected, missing, left int) {
		t.Helper()
		if state == nil || state.Settled != settled || state.AnsweredCount != answeredCount || state.ExpectedCount != expected ||
			len(state.Missing) != missing || len(state.Left) != left {
			t.Errorf("%s: %+v", name, state)
		}
	}
	if state := build(apiv3.QuestionAnswerModeAny, nil, agent); state != nil {
		t.Errorf("no human: %+v", state)
	}
	check("any open", build(apiv3.QuestionAnswerModeAny, nil, personA, personB, agent), false, 0, 1, 2, 0)
	check("any settled", build(apiv3.QuestionAnswerModeAny, &answeredAt, answered, personB), true, 1, 1, 0, 0)
	check("each open", build(apiv3.QuestionAnswerModeEach, nil, personA, personB, agent), false, 0, 2, 2, 0)
	check("each partial", build(apiv3.QuestionAnswerModeEach, nil, answered, personB), false, 1, 2, 1, 0)
	passed := personB
	passed.DoneAt = &answeredAt
	check("each closed", build(apiv3.QuestionAnswerModeEach, nil, answered, passed), true, 1, 1, 0, 0)
	if got := build(apiv3.QuestionAnswerModeEach, nil, personA, passed); got.ExpectedCount != 1 || len(got.Closed) != 1 || got.Settled {
		t.Errorf("closed without answering: %+v", got)
	}
	check("each left", build(apiv3.QuestionAnswerModeEach, nil, answered, gone), true, 1, 1, 0, 1)
	partial := build(apiv3.QuestionAnswerModeEach, nil, answered, personB)
	if got := partial.Answers[0]; got.Name != "Person A" || got.Text != "yes" || got.AnsweredAt == "" || got.Handle == "" {
		t.Errorf("answer entry: %+v", got)
	}
	legacy := BuildQuestionAnswerState(apiv3.QuestionAnswerModeAny, &answeredAt, &personA.AgentID, []int{1}, "old", false, true,
		[]QuestionRecipientFact{personA, personB})
	if len(legacy.Answers) != 1 || legacy.Answers[0].Text != "old" || legacy.Answers[0].AgentID != personA.AgentID {
		t.Errorf("legacy: %+v", legacy)
	}
}

func TestQuestionAnswerStateMarksAutomaticAnswers(t *testing.T) {
	t.Parallel()
	answeredAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	userID := int64(1)
	rec := QuestionRecipientFact{AgentID: 11, UserID: &userID, AgentName: "a", AgentType: "human", AnsweredAt: &answeredAt, AnswerText: "yes"}
	build := func(isOperator bool) apiv3.QuestionRecipientAnswer {
		return BuildQuestionAnswerState(apiv3.QuestionAnswerModeAny, &answeredAt, nil, nil, "", true, isOperator,
			[]QuestionRecipientFact{rec}).Answers[0]
	}
	if got := build(true); got.Automatic == nil || got.Text != "yes" {
		t.Errorf("the person reads the field: %+v", got)
	}
	if got := build(false); got.Automatic != nil || got.Text != AutomaticAnswerText("yes") {
		t.Errorf("anyone else reads the mark in the text: %+v", got)
	}
}

func TestDeliveryAnswerProgressAndLeaveNote(t *testing.T) {
	t.Parallel()
	state := &apiv3.QuestionAnswerState{
		Mode: apiv3.QuestionAnswerModeEach, AnsweredCount: 1, ExpectedCount: 2,
		Missing: []apiv3.QuestionMissingPerson{{Handle: "@b@odea"}},
	}
	got := BuildDeliveryAnswerProgress(state)
	if got == nil || got.AnsweredCount != 1 || got.ExpectedCount != 2 || !slices.Equal(got.Missing, []string{"@b@odea"}) {
		t.Errorf("progress: %+v", got)
	}
	if BuildDeliveryAnswerProgress(&apiv3.QuestionAnswerState{Mode: apiv3.QuestionAnswerModeAny}) != nil ||
		BuildDeliveryAnswerProgress(nil) != nil {
		t.Error("only each-person questions report progress")
	}
	note := FormatQuestionLeaveUnblockNote([]QuestionUnblocked{
		{RequestID: 1, Mode: apiv3.QuestionAnswerModeEach, Settled: true, AnsweredCount: 1, ExpectedCount: 1},
		{RequestID: 2, Mode: apiv3.QuestionAnswerModeEach, AnsweredCount: 1, ExpectedCount: 2, MissingHandles: []string{"@b@odea"}},
		{RequestID: 3},
		{RequestID: 4, Mode: apiv3.QuestionAnswerModeEach},
	})
	for _, want := range []string{
		"#1 unblocked: 1/1",
		"#2: 1/2 answered — still waiting for @b@odea",
		"#3 unblocked: no remaining human recipients.",
		"#4 unblocked: no remaining human recipients. Nobody answered: the question is withdrawn.",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("missing %q in %q", want, note)
		}
	}
	if strings.Contains(FormatQuestionLeaveUnblockNote([]QuestionUnblocked{{RequestID: 3}}), "withdrawn") {
		t.Error("any-mode leave note must not claim the question was withdrawn")
	}
	if FormatQuestionLeaveUnblockNote(nil) != "" {
		t.Error("no question, no note")
	}
}

func TestCarriesSystemAnswer(t *testing.T) {
	t.Parallel()
	left := string(MessageEventLeft)
	if !CarriesSystemAnswer(left, []byte(`{"unblocked_questions":[4]}`)) {
		t.Error("a departure that unblocks carries an answer")
	}
	if CarriesSystemAnswer(left, []byte(`{}`)) || CarriesSystemAnswer("joined", []byte(`{"unblocked_questions":[4]}`)) {
		t.Error("nothing else does")
	}
	if !CarriesSystemAnswer(string(EventKindQuestionExpired), nil) {
		t.Error("an expiry carries the outcome the author waits for")
	}
}
