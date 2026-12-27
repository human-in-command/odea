package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestADeckFiledWithoutAnAnswerThenTakenOutReachesTheListsAgain(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	reviewed, out := now.Add(-2*time.Hour), now.Add(-time.Hour)
	row := DeckInboxRow{ID: 5, DeckState: "reviewed", Round: 1, Nature: "decide", Audience: "human", ThreadState: "open", ReviewedAt: &reviewed, OpenedAt: &reviewed}
	for _, c := range []struct {
		name      string
		dismissed *time.Time
		listed    bool
	}{{"the reader who took it out", &out, true}, {"another reader", nil, false}} {
		row.DismissedAt = c.dismissed
		item := DeckInboxItem{row: row, state: "open"}
		item.reader = scopeTestReader(item.readerInput(), 1)
		_, pile := selectForYouDeckItems([]DeckInboxItem{item})
		forMe, toDecide := keepDeckView(item, "for_me"), keepDeckView(item, "to_decide")
		if (len(pile) == 1) != c.listed || forMe != c.listed || toDecide != c.listed {
			t.Errorf("%s: For You %v, for_me %v, to_decide %v, want %v", c.name, len(pile) == 1, forMe, toDecide, c.listed)
		}
	}
}

func TestAFiledDecisionDeckCommentedByItsAuthorStaysFiled(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	filed := now.Add(-time.Hour)
	row := DeckInboxRow{ID: 5, DeckState: "reviewed", Round: 1, Nature: "decide", Audience: "human", ThreadState: "open", FiledAt: &filed}
	items := assembleDeckInboxItems([]DeckInboxRow{row}, nil, map[int64]DeckNews{5: {Replies: 1}}, nil, now)
	item := items[0]
	item.reader = scopeTestReader(item.readerInput(), 1)
	if item.state != "modified" || !keepDeckView(item, "filed") || keepDeckView(item, "for_me") {
		t.Errorf("state %q, filed %v, for_me %v", item.state, keepDeckView(item, "filed"), keepDeckView(item, "for_me"))
	}
}

func TestADeckWithAnOpenThreadIsNotFiledAutomatically(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	closed := now.Add(-5 * 24 * time.Hour)
	for _, c := range []struct {
		thread     string
		openBeside bool
		want       string
	}{{"closed", true, "new"}, {"open", true, "new"}, {"closed", false, "filed"}} {
		row := DeckInboxRow{ID: 5, DeckState: "ready", Audience: "human", ThreadState: c.thread, ThreadClosedAt: &closed, AnyThreadOpen: c.openBeside}
		state, _ := computeDeckState(row, DeckNews{}, now)
		reader := domain.DeckReaderOf((DeckInboxItem{row: row}).readerInput(), now)
		if state != c.want || (reader.State == domain.DeckReaderFiled) != (c.want == "filed") {
			t.Errorf("thread %s, another open %v: state %q, reader %q", c.thread, c.openBeside, state, reader.State)
		}
	}
}

func TestThreadsClosedAtDoesNotDependOnTheRowPickedAmongClosedAndArchivedThreads(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	closed := now.Add(-5 * 24 * time.Hour)
	for _, thread := range []string{"closed", "archived"} {
		row := DeckInboxRow{ID: 5, DeckState: "ready", Audience: "human", ThreadState: thread, LastThreadClosedAt: &closed}
		reader := domain.DeckReaderOf((DeckInboxItem{row: row}).readerInput(), now)
		if reader.State != domain.DeckReaderFiled {
			t.Errorf("row of the %s thread: reader %q, want filed", thread, reader.State)
		}
	}
}
