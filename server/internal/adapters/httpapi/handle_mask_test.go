package httpapi

import (
	"strings"
	"testing"
	"time"
)

// foreignMask shows the agent `x@m9` of someone else by its public name.
var foreignMask = maskerOf(map[string]string{"x@m9": "Pub"})

func TestMaskerOfMasksTheHandleWithOrWithoutSessionCode(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"x@m9": "Pub", "x@m9#k3": "Pub", "a@m1": "a@m1", "louis": "louis", "": ""} {
		if got := foreignMask(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if noHandleMask("x@m9") != "x@m9" {
		t.Error("no mask keeps the handle")
	}
}

func fixtureRequestDetail() (requestRow, requestStatusesResponse) {
	s := func(v string) *string { return &v }
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	q := requestRow{
		threadID: 7, content: "question?", createdAt: at, answeredAt: &at,
		authorName: s("x"), authorMach: s("m9"), authorType: s("codex"), authorCode: s("k3"), authorRole: s("lead"),
		answeredByName: s("x"), answeredByMach: s("m9"), answeredByType: s("codex"), answeredByCode: s("k4"), answeredByRole: s("dev"),
	}
	st := requestStatusResponse{Recipient: "x@m9#k5", State: "done", Result: s("ok")}
	st.Line = formatRequestStatusLine(st.Recipient, string(st.State), nil, st.Result)
	own := requestStatusResponse{Recipient: "a@m1#k1", State: "pending"}
	own.Line = formatRequestStatusLine(own.Recipient, string(own.State), nil, nil)
	statuses := requestStatusesResponse{Statuses: []requestStatusResponse{st, own}}
	statuses.Recipients = statuses.Statuses
	statuses.Text = st.Line + "\n" + own.Line
	return q, statuses
}

func TestRequestDetailMasksTheAuthor(t *testing.T) {
	t.Parallel()
	q, st := fixtureRequestDetail()
	d := maskRequestDetail(buildRequestDetail(1, q, st), foreignMask)
	a := d.Author
	if a.Handle != "Pub" || a.Name != "Pub" || a.SessionCode != nil || a.SessionRole != nil {
		t.Fatalf("author: %+v", a)
	}
}

func TestRequestDetailMasksTheAuthorOfTheAnswer(t *testing.T) {
	t.Parallel()
	q, st := fixtureRequestDetail()
	d := maskRequestDetail(buildRequestDetail(1, q, st), foreignMask)
	a := d.Answer.AnsweredBy
	if a.Handle != "Pub" || a.Name != "Pub" || a.SessionCode != nil || a.SessionRole != nil {
		t.Fatalf("answered_by: %+v", a)
	}
}

func TestRequestDetailMasksTheRecipients(t *testing.T) {
	t.Parallel()
	q, st := fixtureRequestDetail()
	d := maskRequestDetail(buildRequestDetail(1, q, st), foreignMask)
	r := d.Request
	if r.Statuses[0].Recipient != "Pub" || r.Statuses[0].Line != "Pub: done — ok" || r.Recipients[0].Recipient != "Pub" {
		t.Fatalf("recipient: %+v", r.Statuses[0])
	}
	if r.Statuses[1].Recipient != "a@m1#k1" {
		t.Fatalf("an own agent stays as it is: %+v", r.Statuses[1])
	}
	if strings.Contains(r.Text, "x@m9") || !strings.Contains(r.Text, "a@m1#k1: pending") {
		t.Fatalf("text: %q", r.Text)
	}
}

func TestDecisionMasksTheAuthor(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	r := threadDecisionRow{ID: 1, ThreadID: 7, Kind: "decision", CreatedAt: time.Now(), AuthorName: s("x"), AuthorMachine: s("m9"), SessionCode: "k3"}
	got := threadDecisionToJSON(r, foreignMask)
	if got.Author == nil || *got.Author != "Pub" {
		t.Fatalf("author: %v", got.Author)
	}
}

func TestDecisionMasksWhoSaidIt(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	r := threadDecisionRow{ID: 1, ThreadID: 7, Kind: "decision", CreatedAt: time.Now(), SaidByName: s("x"), SaidByMachine: s("m9")}
	got := threadDecisionToJSON(r, foreignMask)
	if got.SaidBy == nil || got.SaidBy.Name != "Pub" || got.SaidBy.Handle != "Pub" || got.SaidBy.Machine != "" {
		t.Fatalf("said_by: %+v", got.SaidBy)
	}
}

func TestGoalReviewedByIsMasked(t *testing.T) {
	t.Parallel()
	b := &threadListBuilder{mask: foreignMask}
	if got := b.maskText("x@m9#k3"); got != "Pub" {
		t.Fatalf("goal_reviewed_by: %q", got)
	}
	if got := (&threadListBuilder{}).maskText("x@m9"); got != "x@m9" {
		t.Fatalf("no mask: %q", got)
	}
}

func TestHiddenByIsMasked(t *testing.T) {
	t.Parallel()
	d := &messagesPageData{mask: foreignMask}
	h := "x@m9"
	if got := maskedPtr(d.mask, &h); got == nil || *got != "Pub" {
		t.Fatalf("hidden_by: %v", got)
	}
	if maskedPtr(foreignMask, nil) != nil {
		t.Fatal("no handle, nothing shown")
	}
}
