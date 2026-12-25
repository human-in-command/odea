package ui

import (
	"testing"
	"time"
)

func TestAFiledDeckStaysFiledWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	filed := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	row := DeckInboxRow{ID: 5, DeckState: "draft", Round: 2, FiledAt: &filed, ThreadState: "open"}
	news := map[int64]DeckNews{5: {Modified: 1}}
	items := assembleDeckInboxItems([]DeckInboxRow{row}, nil, news, nil, filed.Add(time.Hour))
	if items[0].state != "filed" || items[0].news.HasAny() {
		t.Errorf("state %q, news %+v", items[0].state, items[0].news)
	}
}

func TestAnUnreadNextVersionReachesBothListsWithoutAQuestion(t *testing.T) {
	t.Parallel()
	ready := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	before, after := ready.Add(-time.Hour), ready.Add(time.Hour)
	for _, c := range []struct {
		opened *time.Time
		listed bool
	}{{nil, true}, {&before, true}, {&after, false}} {
		row := DeckInboxRow{ID: 5, DeckState: "ready", Round: 2, Nature: "decide", Audience: "human", ThreadState: "open", ReadyAt: &ready, OpenedAt: c.opened}
		item := DeckInboxItem{row: row, state: "open"}
		_, pile := selectForYouDeckItems([]DeckInboxItem{item})
		if (len(pile) == 1) != c.listed || keepDeckView(item, "for_me") != c.listed {
			t.Errorf("opened %v: in For you %v, in for_me %v, want %v", c.opened, len(pile) == 1, keepDeckView(item, "for_me"), c.listed)
		}
	}
}
