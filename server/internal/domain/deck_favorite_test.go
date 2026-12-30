package domain

import (
	"slices"
	"testing"
	"time"
)

func favoriteDeck() []Block {
	panel := func(id int64) Block {
		text := "Panel\nbody"
		beside := false
		return Block{ID: id, Type: "text", Content: &text, Beside: &beside}
	}
	return []Block{panel(1), panel(2), {ID: 10, Type: "section"}, panel(11), panel(12)}
}

func favoriteIDs(blocks []Block, marks []FavoriteMark) []int64 {
	ApplyFavorites(blocks, marks)
	var out []int64
	for _, b := range blocks {
		if b.Favorite {
			out = append(out, b.ID)
		}
	}
	return out
}

func TestSetFavorite(t *testing.T) {
	markedAt := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	blocks := favoriteDeck()
	var marks []FavoriteMark
	mark := func(blockID int64, favorite bool) bool {
		t.Helper()
		markedAt = markedAt.Add(time.Minute)
		next, changed, refusal := SetFavorite(blocks, marks, blockID, favorite, 7, markedAt)
		if refusal != nil {
			t.Fatalf("mark %d: %v", blockID, refusal)
		}
		marks = next
		return changed
	}
	expect := func(want ...int64) {
		t.Helper()
		if got := favoriteIDs(blocks, marks); !slices.Equal(got, want) {
			t.Fatalf("favorites = %v, want %v", got, want)
		}
	}

	expect()
	mark(1, true)
	mark(11, true)
	expect(1, 11)
	mark(2, true)
	expect(2, 11)
	if mark(2, true) || mark(1, false) {
		t.Fatal("a panel already as asked changes nothing")
	}
	mark(2, false)
	expect(11)
	if len(marks) != 2 || marks[0].BlockID != nil {
		t.Fatalf("the removed mark is kept with its date: %+v", marks)
	}
	if _, _, refusal := SetFavorite(blocks, marks, 10, true, 7, markedAt); refusal == nil {
		t.Fatal("a section title cannot be a favorite")
	}
}

func TestApplyFavoritesKeepsTheLatestOfASection(t *testing.T) {
	early := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	first, second := int64(1), int64(2)
	got := favoriteIDs(favoriteDeck(), []FavoriteMark{
		{SectionID: 0, BlockID: &first, At: early},
		{SectionID: 10, BlockID: &second, At: early.Add(time.Minute)},
	})
	if !slices.Equal(got, []int64{2}) {
		t.Fatalf("favorites = %v, want [2]", got)
	}
}
