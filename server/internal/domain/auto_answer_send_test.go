package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func okFacts() AutoAnswerFacts {
	zero, session := 0, int64(5)
	return AutoAnswerFacts{
		RequestID: 9, ThreadState: ThreadStateOpen, AskedUserID: 7, CreatedAt: autoAnswerT0,
		Options: []string{"yes", "no"}, Recommended: &zero, Confidences: []int{92, 8},
		Stakes: apiv3.CardStakesNone, Pending: true, Global: setting(apiv3.AutoAnswerThresholdFrom90),
		AuthorUserID: 7, AuthorAgentType: "claude-code", AuthorSessionID: &session,
		Participants: []AutoAnswerParticipant{{UserID: 7, AgentType: "claude-code"}, {UserID: 7, AgentType: "human"}},
	}
}

func TestPlanAutoAnswerSendLeavesNothingInDoubt(t *testing.T) {
	now := autoAnswerT0.Add(time.Hour)
	for name, mutate := range map[string]func(*AutoAnswerFacts){
		"answered or withdrawn":            func(f *AutoAnswerFacts) { f.Pending = false },
		"closed thread":                    func(f *AutoAnswerFacts) { f.ThreadState = ThreadStateClosed },
		"taken":                            func(f *AutoAnswerFacts) { f.Held = true },
		"never":                            func(f *AutoAnswerFacts) { f.Global = setting(apiv3.AutoAnswerThresholdNever) },
		"threshold changed after the card": func(f *AutoAnswerFacts) { f.Global.SetAt = autoAnswerT0.Add(time.Second) },
		"project threshold removed after the card": func(f *AutoAnswerFacts) {
			f.Project = &AutoAnswerSetting{SetAt: autoAnswerT0.Add(time.Second)}
		},
		"no session":     func(f *AutoAnswerFacts) { f.AuthorSessionID = nil },
		"other owner":    func(f *AutoAnswerFacts) { f.AuthorUserID = 8 },
		"gateway author": func(f *AutoAnswerFacts) { f.AuthorGateway = true },
		"guest in thread": func(f *AutoAnswerFacts) {
			f.Participants = append(f.Participants, AutoAnswerParticipant{UserID: 7, Gateway: true})
		},
		"outsider": func(f *AutoAnswerFacts) {
			f.Participants = append(f.Participants, AutoAnswerParticipant{UserID: 8, AgentType: "codex"})
		},
		"second human": func(f *AutoAnswerFacts) {
			f.Participants = append(f.Participants, AutoAnswerParticipant{UserID: 8, AgentType: "human", TeamMember: true})
		},
	} {
		f := okFacts()
		mutate(&f)
		if _, ok := PlanAutoAnswerSend(f, time.Time{}, now); ok {
			t.Errorf("%s: the card must stay with the human", name)
		}
	}
}

func TestPlanAutoAnswerSendWaitsAfterAStart(t *testing.T) {
	start := autoAnswerT0.Add(3 * time.Hour)
	notBefore := start.Add(AutoAnswerDelay)
	if at, ok := PlanAutoAnswerSend(okFacts(), notBefore, start); !ok || !at.Equal(notBefore) {
		t.Fatalf("overdue card: got %v %v, want %v", at, ok, notBefore)
	}
	if at, ok := PlanAutoAnswerSend(okFacts(), autoAnswerT0, start); !ok || !at.Equal(autoAnswerT0.Add(AutoAnswerDelay)) {
		t.Fatalf("running worker: got %v %v", at, ok)
	}
}

func TestAutoAnswerCorrectionText(t *testing.T) {
	got := AutoAnswerCorrectionText(9, "yes", "no")
	for _, want := range []string{"CORRECTION to question #9.", `The answer "yes" was sent automatically`, `The right answer is: "no".`, "4. Tell"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

// An agent reads these three texts; none names the threshold or its value.
func TestAutoAnswerTextsNeverNameTheThreshold(t *testing.T) {
	texts := []string{
		AutomaticAnswerText("yes"),
		AutoAnswerCorrectionText(9, "yes", "no"),
		AutoAnswerCorrectionResult("yes", "no"),
	}
	for _, text := range texts {
		lower := strings.ToLower(text)
		banned := []string{"threshold", "confidence"}
		for _, th := range apiv3.AllAutoAnswerThresholds() {
			if th != apiv3.AutoAnswerThresholdNever {
				banned = append(banned, string(th))
			}
		}
		for _, word := range banned {
			if strings.Contains(lower, word) {
				t.Errorf("%q names %q", text, word)
			}
		}
	}
}

func TestAutomaticAnswerAsAMemoryDecision(t *testing.T) {
	at := autoAnswerT0
	card := MemoryCard{MessageID: 9, Options: []string{"yes", "no"}, AnswerOptions: []int{0}, AnsweredAt: &at, AnsweredByHuman: true}
	card.AutoAnswer = apiv3.AutoAnswerStatusSent
	got, ok := MemoryDecisionFromCard(card)
	if !ok || got.SaidByHuman || got.Answer != AutomaticAnswerText("yes") {
		t.Fatalf("sent: %+v, %v", got, ok)
	}
	card.AutoAnswer = apiv3.AutoAnswerStatusCorrected
	if got, ok := MemoryDecisionFromCard(card); ok {
		t.Fatalf("a corrected answer is no longer a decision: %+v", got)
	}
	card.AutoAnswer = apiv3.AutoAnswerStatusHeld
	if got, ok := MemoryDecisionFromCard(card); !ok || !got.SaidByHuman || got.Answer != "yes" {
		t.Fatalf("a taken card answered by the person: %+v, %v", got, ok)
	}
}

func TestAutomaticAnswerBodyJoinsChosenOptionsAndText(t *testing.T) {
	t.Parallel()
	options := []string{"a", "b", "c"}
	got := AutomaticAnswerBody(options, []int{0, 2, 7, -1}, "  note ")
	if want := AutomaticAnswerText("a — c — note"); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got := AutomaticAnswerBody(options, []int{1}, ""); got != AutomaticAnswerText("b") {
		t.Fatalf("option only: %q", got)
	}
}
