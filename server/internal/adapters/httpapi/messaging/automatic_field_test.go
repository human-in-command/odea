package messaging

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

var (
	automaticAgent = domain.Actor{Kind: domain.ActorSession, UserID: 1}
	automaticHuman = domain.Actor{Kind: domain.ActorOperator, UserID: 1}
)

func assertAutomatic(t *testing.T, route string, render func(domain.Actor) any) {
	t.Helper()
	for _, c := range []struct {
		actor domain.Actor
		want  bool
	}{{automaticAgent, false}, {domain.Actor{Kind: domain.ActorGateway}, false}, {automaticHuman, true}} {
		b, err := json.Marshal(render(c.actor))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(b), `"automatic"`); got != c.want || (got && !strings.Contains(string(b), `"automatic":true`)) {
			t.Errorf("%s as %v: %s", route, c.actor.Kind, b)
		}
	}
}

func TestMessagePageAutomaticFieldAndCardFields(t *testing.T) {
	t.Parallel()
	d := &messagesPageData{extras: map[int64]messageExtra{1: {automatic: true, confidences: []int{90, 10}, stakes: "none"}}}
	m := domain.Message{ID: 1, Kind: domain.MessageKindMessage}
	render := func(a domain.Actor) any { return d.item(a, m, map[string]string{}, nil) }
	assertAutomatic(t, "read", render)
	b, err := json.Marshal(render(automaticAgent))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"confidences":[90,10]`, `"stakes":"none"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("an agent must read %s: %s", want, b)
		}
	}
}

func TestRequestDetailAutomaticFieldAndCardFields(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	q := requestRow{answeredAt: &at, automatic: true, confidencesRaw: []byte(`[80,20]`), stakes: "access"}
	render := func(a domain.Actor) any { return buildRequestDetail(a, 1, q, requestStatusesResponse{}, nil) }
	assertAutomatic(t, "show-request", render)
	d := buildRequestDetail(automaticAgent, 1, q, requestStatusesResponse{}, nil)
	if len(d.Confidences) != 2 || d.Confidences[0] != 80 || d.Stakes != "access" {
		t.Errorf("card fields: %v %q", d.Confidences, d.Stakes)
	}
}

func TestThreadDecisionAutomaticField(t *testing.T) {
	t.Parallel()
	assertAutomatic(t, "decisions", func(a domain.Actor) any {
		return threadDecisionToJSON(a, threadDecisionRow{ID: 1, CitesAutomaticAnswer: true}, passNames)
	})
}

// An automatic answer is marked in its text for every reader but the person:
// the automatic field stays theirs, so an agent or a guest reads the wording
// in the body. A corrected answer keeps its mark (the first answer stays
// written), so it reads the same way.
func TestRequestDetailAutomaticAnswerBodyByReader(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	automatic := requestRow{
		answeredAt:    &at,
		automatic:     true,
		optionsRaw:    []byte(`["yes","no"]`),
		answerOptsRaw: []byte(`[0]`),
	}
	marked := domain.AutomaticAnswerText("yes")
	for _, a := range []domain.Actor{automaticAgent, {Kind: domain.ActorGateway}} {
		if got := buildRequestAnswer(a, automatic).Body; got != marked {
			t.Errorf("%v reads %q, want %q", a.Kind, got, marked)
		}
	}
	human := buildRequestAnswer(automaticHuman, automatic)
	if human.Body != "" || human.Automatic == nil || !*human.Automatic {
		t.Errorf("the person keeps an empty body and the automatic field: %+v", human)
	}
	typed := automatic
	typed.automatic = false
	typedText := "typed by the human"
	typed.answerText = &typedText
	if got := buildRequestAnswer(automaticAgent, typed).Body; got != typedText {
		t.Errorf("a typed answer keeps its text: %q", got)
	}
}
