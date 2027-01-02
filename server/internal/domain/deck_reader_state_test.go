package domain

import (
	"testing"
	"time"
)

func TestDeckReaderOf(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	before := func(ago time.Duration) *time.Time {
		v := now.Add(-ago)
		return &v
	}
	ask := []DeckChoice{{Key: "a", Label: "A"}}
	taken := "a"
	panels := []Block{{ID: 1, Choices: ask}, {ID: 2, Choices: ask, Status: &taken}}
	remarked := []Block{{ID: 1, Choices: ask, Remarks: []BlockRemark{{Author: ActorIdentity{AgentType: "human"}}}}}
	one, two := 1, 2
	ready := DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", ReadyAt: before(5 * time.Hour), Panels: panels}
	with := func(change func(*DeckReaderInput)) DeckReaderInput {
		in := ready
		change(&in)
		return in
	}
	closed := func(change func(*DeckReaderInput)) DeckReaderInput {
		return with(func(in *DeckReaderInput) {
			in.State, in.ReviewedAt = DeckStateReviewed, before(3*time.Hour)
			change(in)
		})
	}
	longClosed := before(4 * 24 * time.Hour)

	cases := []struct {
		name string
		in   DeckReaderInput
		want DeckReader
	}{
		{"delivered with choices", ready, DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"opened since delivery", with(func(in *DeckReaderInput) { in.OpenedAt = before(time.Hour) }), DeckReader{State: DeckReaderToAnswer, Remaining: 1}},
		{"all chosen, not sent", with(func(in *DeckReaderInput) { in.Panels = panels[1:] }), DeckReader{State: DeckReaderToAnswer, Unread: true}},
		{"a remark alone is not a choice", with(func(in *DeckReaderInput) { in.Panels = remarked }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"no choice asked", with(func(in *DeckReaderInput) { in.Panels = nil }), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"for agents", with(func(in *DeckReaderInput) { in.Audience = "agents" }), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"archived", with(func(in *DeckReaderInput) { in.Archived = true }), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"next version being written", with(func(in *DeckReaderInput) { in.State, in.Round = DeckStateDraft, 2 }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"first draft", with(func(in *DeckReaderInput) { in.State = DeckStateDraft }), DeckReader{State: DeckReaderInPreparation}},

		{"filed by this person", closed(func(in *DeckReaderInput) { in.FiledAt = before(2 * time.Hour) }), DeckReader{State: DeckReaderFiled}},
		{"filed comes before answered", closed(func(in *DeckReaderInput) { in.FiledAt, in.AnsweredRound = before(2*time.Hour), &one }), DeckReader{State: DeckReaderFiled}},
		{"news does not bring back a deck that asks", closed(func(in *DeckReaderInput) { in.FiledAt, in.News = before(2*time.Hour), true }), DeckReader{State: DeckReaderFiled}},
		{"news brings back a document", closed(func(in *DeckReaderInput) { in.FiledAt, in.News, in.Panels = before(2*time.Hour), true, nil }), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"a new delivery brings back any deck", with(func(in *DeckReaderInput) { in.FiledAt = before(6 * time.Hour) }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"delivered before it was filed", with(func(in *DeckReaderInput) { in.FiledAt = before(time.Hour) }), DeckReader{State: DeckReaderFiled}},
		{"filed automatically", with(func(in *DeckReaderInput) { in.ThreadsClosedAt = longClosed }), DeckReader{State: DeckReaderFiled}},
		{"threads closed recently", with(func(in *DeckReaderInput) { in.ThreadsClosedAt = before(time.Hour) }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"taken out since the threads closed", with(func(in *DeckReaderInput) { in.ThreadsClosedAt, in.DismissedAt = longClosed, before(time.Hour) }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},

		{"answered, choices left empty", closed(func(in *DeckReaderInput) { in.AnsweredRound = &one }), DeckReader{State: DeckReaderAnswered}},
		{"answered while the next version is written", with(func(in *DeckReaderInput) { in.State, in.Round, in.AnsweredRound = DeckStateDraft, 2, &one }), DeckReader{State: DeckReaderAnswered}},
		{"new delivery after an answer", with(func(in *DeckReaderInput) { in.Round, in.AnsweredRound = 2, &one }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"new delivery asking nothing", with(func(in *DeckReaderInput) { in.Round, in.AnsweredRound, in.Panels = 2, &one, nil }), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"answered comes before to answer", closed(func(in *DeckReaderInput) {
			in.Round, in.AnsweredRound, in.DismissedAt = 2, &two, before(time.Hour)
		}), DeckReader{State: DeckReaderAnswered}},

		{"closed without an answer", closed(func(*DeckReaderInput) {}), DeckReader{State: DeckReaderToRead, Unread: true}},
		{"taken out of the filed list", closed(func(in *DeckReaderInput) { in.DismissedAt = before(time.Hour) }), DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}},
		{"taken out before it was closed again", closed(func(in *DeckReaderInput) { in.DismissedAt = before(4 * time.Hour) }), DeckReader{State: DeckReaderToRead, Unread: true}},
	}
	for _, c := range cases {
		got := DeckReaderOf(c.in, now)
		if got.Answered != DeckAnswered(string(c.in.State), c.in.Round, c.in.AnsweredRound) {
			t.Errorf("%s: answered %v", c.name, got.Answered)
		}
		got.Answered, got.Inbox, got.Filing = false, "", ""
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestAnAnsweredDocumentStaysAnsweredOnceItsThreadFilesIt(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	closed := now.Add(-4 * 24 * time.Hour)
	one := 1
	got := DeckReaderOf(DeckReaderInput{State: DeckStateReviewed, Round: 1, Audience: "human", AnsweredRound: &one, ThreadsClosedAt: &closed}, now)
	want := DeckReader{State: DeckReaderFiled, Answered: true, Inbox: ForYouItemStateFiled, Filing: DeckInboxCommentAutomatic}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestANewVersionOfAnOpenedDocumentIsModified(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	opened, ready := now.Add(-2*time.Hour), now.Add(-time.Hour)
	got := DeckReaderOf(DeckReaderInput{State: DeckStateReady, Round: 2, Audience: "human", OpenedAt: &opened, ReadyAt: &ready}, now)
	if got.Inbox != ForYouItemStateModified || !got.Unread {
		t.Errorf("got %+v", got)
	}
}

func TestDeckFiledWithoutPanelsMatchesDeckReaderOf(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	filed := now.Add(-2 * time.Hour)
	olderReady := now.Add(-3 * time.Hour)
	newerReady := now.Add(-time.Hour)
	oldClosed := now.Add(-4 * 24 * time.Hour)
	withChoice := []Block{{ID: 1, Choices: DefaultDeckChoices()}}

	cases := []struct {
		name string
		in   DeckReaderInput
		want bool
	}{
		{"filed without news", DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", FiledAt: &filed, ReadyAt: &olderReady}, true},
		{"filed with news depends on panels", DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", FiledAt: &filed, News: true}, false},
		{"filed with newer ready", DeckReaderInput{State: DeckStateReady, Round: 2, Audience: "human", FiledAt: &filed, ReadyAt: &newerReady}, false},
		{"auto filed", DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", ThreadsClosedAt: &oldClosed}, true},
		{"auto filed with manual filing and news depends on panels", DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", FiledAt: &filed, FiledComment: "manual note", News: true, ThreadsClosedAt: &oldClosed}, false},
		{"first draft in preparation", DeckReaderInput{State: DeckStateDraft, Round: 1, Audience: "human", FiledAt: &filed}, false},
		{"unfiled", DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human"}, false},
	}
	for _, tc := range cases {
		if got := DeckFiledWithoutPanels(tc.in, now); got != tc.want {
			t.Errorf("%s: DeckFiledWithoutPanels = %v, want %v", tc.name, got, tc.want)
		}
		if tc.want {
			noPanels := DeckReaderOf(tc.in, now)
			withPanelsIn := tc.in
			withPanelsIn.Panels = withChoice
			withPanels := DeckReaderOf(withPanelsIn, now)
			if noPanels.State != DeckReaderFiled || noPanels != withPanels {
				t.Errorf("%s: panel independence violated: without=%+v with=%+v", tc.name, noPanels, withPanels)
			}
		}
	}
	combined := DeckReaderInput{State: DeckStateReady, Round: 1, Audience: "human", FiledAt: &filed, FiledComment: "manual note", News: true, ThreadsClosedAt: &oldClosed}
	combinedWithPanels := combined
	combinedWithPanels.Panels = withChoice
	if DeckReaderOf(combined, now).Filing == DeckReaderOf(combinedWithPanels, now).Filing {
		t.Fatal("expected auto-filed deck with manual filing and news to differ on Filing depending on panels")
	}
}
