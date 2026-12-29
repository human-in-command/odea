package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"strings"
	"testing"
	"time"
)

var passNames httpx.AgentNamer = func(_ int64, handle string) string { return handle }

const (
	foreignID = int64(5)
	ownID     = int64(6)
	humanID   = int64(7)
)

// maskRows: an agent of someone else (account 2), one of the viewer (account 1), a person.
func maskRows() map[int64]httpx.AgentIdentityRow {
	return map[int64]httpx.AgentIdentityRow{
		foreignID: {AgentID: foreignID, Handle: "x@m9", Name: "x", Machine: "m9", AgentType: "codex", PublicName: "Pub", OwnerUserID: 2},
		ownID:     {AgentID: ownID, Handle: "a@m1", Name: "a", Machine: "m1", AgentType: "claude", OwnerUserID: 1},
		humanID:   {AgentID: humanID, Handle: "lou@agora", Name: "lou", Machine: "agora", AgentType: "human", OwnerUserID: 2},
	}
}

func TestNamerShowsOnlyThePublicNameOfAnotherAccountsAgent(t *testing.T) {
	t.Parallel()
	name := httpx.NamerFromRows(1, maskRows())
	for _, c := range []struct {
		id         int64
		handle, to string
	}{
		{foreignID, "x@m9#k3", "Pub"},
		{ownID, "a@m1#k1", "a@m1#k1"},
		{humanID, "lou@agora", "lou@agora"},
		{0, "louis", "louis"},
	} {
		if got := name(c.id, c.handle); got != c.to {
			t.Errorf("%d %q: got %q, want %q", c.id, c.handle, got, c.to)
		}
	}
}

// Whose an agent is cannot be read: no machine and no session shows.
func TestNamerAndMaskFailClosed(t *testing.T) {
	t.Parallel()
	name := httpx.NamerFromRows(1, nil)
	if got := name(foreignID, "x@m9#k3"); got != "x" {
		t.Fatalf("namer: %q", got)
	}
	mask := httpx.MaskFromRows(1, nil)
	for in, want := range map[string]string{"x@m9": "x", "x@m9#k3": "x", "louis": "louis"} {
		if got := mask(in); got != want {
			t.Errorf("mask %q: got %q, want %q", in, got, want)
		}
	}
}

func TestMaskFromRowsKeepsTheViewersOwnAndPeople(t *testing.T) {
	t.Parallel()
	mask := httpx.MaskFromRows(1, maskRows())
	for in, want := range map[string]string{"x@m9#k3": "Pub", "a@m1": "a@m1", "lou@agora": "lou@agora", "": ""} {
		if got := mask(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestRequestDetailMasksTheAuthor(t *testing.T) {
	t.Parallel()
	a := maskedRequest().Author
	if a.Handle != "Pub" || a.Name != "Pub" || a.SessionCode != nil || a.SessionRole != nil {
		t.Fatalf("author: %+v", a)
	}
}

func TestRequestDetailMasksTheAuthorOfTheAnswer(t *testing.T) {
	t.Parallel()
	a := maskedRequest().Answer.AnsweredBy
	if a.Handle != "Pub" || a.Name != "Pub" || a.SessionCode != nil || a.SessionRole != nil {
		t.Fatalf("answered_by: %+v", a)
	}
}

func TestRequestDetailMasksTheRecipients(t *testing.T) {
	t.Parallel()
	r := maskedRequest().Request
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

func TestHiddenByIsMasked(t *testing.T) {
	t.Parallel()
	h := "x@m9"
	if got := httpx.MaskedPtr(httpx.MaskFromRows(1, maskRows()), &h); got == nil || *got != "Pub" {
		t.Fatalf("hidden_by: %v", got)
	}
	if httpx.MaskedPtr(httpx.MaskFromRows(1, maskRows()), nil) != nil {
		t.Fatal("no handle, nothing shown")
	}
}

func fixtureRequestDetail() (requestRow, requestStatusesResponse, []int64) {
	s := func(v string) *string { return &v }
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	q := requestRow{
		threadID: 7, content: "question?", createdAt: at, answeredAt: &at,
		authorName: s("x"), authorMach: s("m9"), authorType: s("codex"), authorCode: s("k3"), authorRole: s("lead"), authorID: foreignID,
		answeredByName: s("x"), answeredByMach: s("m9"), answeredByType: s("codex"), answeredByCode: s("k4"), answeredByRole: s("dev"), answeredByID: foreignID,
	}
	st := requestStatusResponse{Recipient: "x@m9#k5", State: "done", Result: s("ok")}
	st.Line = httpx.FormatRequestStatusLine(st.Recipient, string(st.State), nil, st.Result)
	own := requestStatusResponse{Recipient: "a@m1#k1", State: "pending"}
	own.Line = httpx.FormatRequestStatusLine(own.Recipient, string(own.State), nil, nil)
	statuses := requestStatusesResponse{Statuses: []requestStatusResponse{st, own}}
	statuses.Recipients = statuses.Statuses
	statuses.Text = st.Line + "\n" + own.Line
	return q, statuses, []int64{foreignID, ownID}
}

func maskedRequest() requestDetailResponse {
	q, st, statusAgentIDs := fixtureRequestDetail()
	return maskRequestDetail(buildRequestDetail(domain.Actor{}, 1, q, st, nil), q.authorID, q.answeredByID, statusAgentIDs, httpx.NamerFromRows(1, maskRows()))
}

// A read that fails shows no machine anywhere in the request.
func TestRequestDetailShowsNoMachineWhenTheOwnerIsUnknown(t *testing.T) {
	t.Parallel()
	q, st, statusAgentIDs := fixtureRequestDetail()
	d := maskRequestDetail(buildRequestDetail(domain.Actor{}, 1, q, st, nil), q.authorID, q.answeredByID, statusAgentIDs, httpx.NamerFromRows(1, nil))
	if d.Author.Handle != "x" || d.Answer.AnsweredBy.Handle != "x" || strings.Contains(d.Request.Text, "m9") {
		t.Fatalf("%+v %+v %q", d.Author, d.Answer.AnsweredBy, d.Request.Text)
	}
}

func TestDecisionMasksTheAuthor(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	r := threadDecisionRow{ID: 1, ThreadID: 7, Kind: "decision", CreatedAt: time.Now(), AuthorID: foreignID, AuthorName: s("x"), AuthorMachine: s("m9"), SessionCode: "k3"}
	got := threadDecisionToJSON(domain.Actor{}, r, httpx.NamerFromRows(1, maskRows()))
	if got.Author == nil || *got.Author != "Pub" {
		t.Fatalf("author: %v", got.Author)
	}
	if got := threadDecisionToJSON(domain.Actor{}, r, httpx.NamerFromRows(1, nil)); *got.Author != "x" {
		t.Fatalf("unknown owner: %q", *got.Author)
	}
}

func TestDecisionMasksWhoSaidIt(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	r := threadDecisionRow{ID: 1, ThreadID: 7, Kind: "decision", CreatedAt: time.Now(), SaidByID: foreignID, SaidByName: s("x"), SaidByMachine: s("m9")}
	got := threadDecisionToJSON(domain.Actor{}, r, httpx.NamerFromRows(1, maskRows()))
	if got.SaidBy == nil || got.SaidBy.Name != "Pub" || got.SaidBy.Handle != "Pub" || got.SaidBy.Machine != "" {
		t.Fatalf("said_by: %+v", got.SaidBy)
	}
}

func TestGoalReviewedByIsMasked(t *testing.T) {
	t.Parallel()
	b := &threadListBuilder{agentsMap: maskRows()}
	b.actor.UserID = 1
	if got := b.maskText("x@m9#k3"); got != "Pub" {
		t.Fatalf("goal_reviewed_by: %q", got)
	}
	if got := b.maskText("a@m1"); got != "a@m1" {
		t.Fatalf("own: %q", got)
	}
}
