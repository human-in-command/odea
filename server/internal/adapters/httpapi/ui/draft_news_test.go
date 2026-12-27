package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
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
		item.reader = domain.DeckReaderOf(item.readerInput(), after)
		_, pile := selectForYouDeckItems([]DeckInboxItem{item})
		if (len(pile) == 1) != c.listed || keepDeckView(item, "for_me") != c.listed {
			t.Errorf("opened %v: in For you %v, in for_me %v, want %v", c.opened, len(pile) == 1, keepDeckView(item, "for_me"), c.listed)
		}
	}
}

func TestForYouReworkDraftExclusion(t *testing.T) {
	t.Parallel()
	readyAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	before := readyAt.Add(-time.Hour)
	one := 1

	cases := []struct {
		name string
		item DeckInboxItem
		want bool
	}{
		{
			name: "draft round 2 already answered",
			item: DeckInboxItem{
				row:      DeckInboxRow{ID: 1, DeckState: "draft", Round: 2, AnsweredRound: &one, Nature: "decide", Audience: "human", ThreadState: "open", ReadyAt: &readyAt, OpenedAt: &readyAt},
				state:    "open",
				toReview: 2,
				turn:     domain.DeckTurnAgent,
				reader:   domain.DeckReader{State: domain.DeckReaderAnswered},
			},
			want: false,
		},
		{
			name: "draft round 2 never answered",
			item: DeckInboxItem{
				row:      DeckInboxRow{ID: 2, DeckState: "draft", Round: 2, Nature: "decide", Audience: "human", ThreadState: "open", ReadyAt: &readyAt, OpenedAt: &readyAt},
				state:    "open",
				toReview: 1,
				turn:     domain.DeckTurnHuman,
				reader:   domain.DeckReader{State: domain.DeckReaderToAnswer},
			},
			want: true,
		},
		{
			name: "ready round 2",
			item: DeckInboxItem{
				row:      DeckInboxRow{ID: 3, DeckState: "ready", Round: 2, Nature: "decide", Audience: "human", ThreadState: "open", ReadyAt: &readyAt, OpenedAt: &readyAt},
				state:    "open",
				toReview: 1,
				turn:     domain.DeckTurnHuman,
				reader:   domain.DeckReader{State: domain.DeckReaderToAnswer},
			},
			want: true,
		},
		{
			name: "ready without choices and with unread version",
			item: DeckInboxItem{
				row:    DeckInboxRow{ID: 4, DeckState: "ready", Round: 2, Nature: "decide", Audience: "human", ThreadState: "open", ReadyAt: &readyAt, OpenedAt: &before},
				state:  "open",
				turn:   domain.DeckTurnNone,
				reader: domain.DeckReader{State: domain.DeckReaderToRead, Unread: true},
			},
			want: true,
		},
	}

	for _, c := range cases {
		_, pile := selectForYouDeckItems([]DeckInboxItem{c.item})
		if got := len(pile) == 1; got != c.want {
			t.Errorf("%s: in For You = %v, want %v", c.name, got, c.want)
		}
	}
}
