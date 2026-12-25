package domain

import (
	"slices"
	"testing"
	"time"
)

func TestDeckRoundRemarks(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	rm := func(id int64, round, m int) BlockRemark { return BlockRemark{ID: id, Round: round, At: at(m)} }
	sent := func(round, m int) DeckSend { return DeckSend{Round: round, At: at(m)} }
	cases := []struct {
		name    string
		remarks []BlockRemark
		sends   []DeckSend
		upTo    int
		want    []int64
	}{
		{"no send: every remark, in order", []BlockRemark{rm(4, 1, 12), rm(5, 1, 11)}, nil, 1, []int64{4, 5}},
		{"what a send took stays out", []BlockRemark{rm(1, 1, 5), rm(2, 1, 10), rm(3, 1, 15)}, []DeckSend{sent(1, 10)}, 1, []int64{3}},
		{"an unsent remark of an earlier version leaves with the next send", []BlockRemark{rm(1, 1, 5), rm(2, 2, 15)}, nil, 2, []int64{1, 2}},
		{"a send never takes a later version", []BlockRemark{rm(1, 2, 5)}, []DeckSend{sent(1, 10)}, 2, []int64{1}},
		{"sending an earlier version leaves the later one", []BlockRemark{rm(1, 1, 5), rm(2, 2, 6)}, nil, 1, []int64{1}},
		{"a send of a later version covers the earlier ones", []BlockRemark{rm(1, 1, 5)}, []DeckSend{sent(2, 10)}, 2, []int64{}},
		{"a message naming no version covers every one", []BlockRemark{rm(1, 3, 5)}, []DeckSend{sent(0, 10)}, 3, []int64{}},
	}
	for _, tc := range cases {
		got := DeckRoundRemarks(tc.remarks, tc.sends, tc.upTo)
		ids := make([]int64, 0, len(got))
		for _, r := range got {
			ids = append(ids, r.ID)
		}
		if !slices.Equal(ids, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, ids, tc.want)
		}
	}
}

func TestDeckExit(t *testing.T) {
	sent := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	before, after := sent.Add(-time.Hour), sent.Add(time.Hour)
	const human, agent = int64(7), int64(9)
	choice := "keep"
	block := func(by int64, at time.Time) Block { return Block{Status: &choice, UpdatedBy: by, UpdatedAt: at} }
	gone := block(human, after)
	gone.ArchivedAt = &after
	for _, c := range []struct {
		name    string
		deck    Deck
		remarks []BlockRemark
		last    *time.Time
		carried int
		tells   bool
	}{
		{"nothing since the send", Deck{ReadyAt: &before, Blocks: []Block{block(human, before), block(agent, after), gone}},
			[]BlockRemark{{At: before}}, &sent, 0, false},
		{"a new remark travels alone", Deck{}, []BlockRemark{{At: before}, {At: after}}, &sent, 1, true},
		{"a choice changed since the send", Deck{Blocks: []Block{block(human, after)}}, []BlockRemark{{At: before}}, &sent, 0, true},
		{"never sent", Deck{}, []BlockRemark{{At: before}, {At: after}}, nil, 2, true},
		{"a version delivered since the send", Deck{ReadyAt: &after}, []BlockRemark{{At: before}}, &sent, 0, true},
	} {
		var sends []DeckSend
		if c.last != nil {
			sends = []DeckSend{{At: *c.last}}
		}
		remarks, tells := DeckExit(c.deck, c.remarks, []int64{human}, sends, 0)
		if len(remarks) != c.carried || tells != c.tells {
			t.Errorf("%s: %d remarks, tells=%v, want %d and %v", c.name, len(remarks), tells, c.carried, c.tells)
		}
	}
}
