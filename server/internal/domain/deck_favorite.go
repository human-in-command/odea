package domain

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"odea/shared/apiv3"
)

// FavoriteMark is what the human last said about the favorite panel of one section.
// SectionID is 0 above the first section; BlockID is nil once the mark was removed.
type FavoriteMark struct {
	SectionID int64
	BlockID   *int64
	ByAgent   int64
	At        time.Time
}

func panelSections(blocks []Block) map[int64]int64 {
	out := make(map[int64]int64, len(blocks))
	var section int64
	for _, b := range blocks {
		if b.Type == "section" && b.ArchivedAt == nil {
			section = b.ID
		}
		if isPanel(b) {
			out[b.ID] = section
		}
	}
	return out
}

// favoritesBySection places the marks on the deck as it is laid out now, one per
// section: the latest wins when a moved panel brought a second one into a section.
// The mark of a block that is no longer a panel is dropped.
func favoritesBySection(blocks []Block, marks []FavoriteMark) map[int64]FavoriteMark {
	sections := panelSections(blocks)
	out := make(map[int64]FavoriteMark, len(marks))
	for _, m := range marks {
		if m.BlockID != nil {
			section, ok := sections[*m.BlockID]
			if !ok {
				continue
			}
			m.SectionID = section
		}
		if held, ok := out[m.SectionID]; !ok || m.At.After(held.At) {
			out[m.SectionID] = m
		}
	}
	return out
}

func ApplyFavorites(blocks []Block, marks []FavoriteMark) {
	favorites := map[int64]bool{}
	for _, m := range favoritesBySection(blocks, marks) {
		if m.BlockID != nil {
			favorites[*m.BlockID] = true
		}
	}
	for i := range blocks {
		blocks[i].Favorite = favorites[blocks[i].ID]
	}
}

// SetFavorite marks or unmarks a panel; marking moves the mark of its section.
func SetFavorite(blocks []Block, marks []FavoriteMark, blockID int64, favorite bool, byAgent int64, at time.Time) (next []FavoriteMark, changed bool, refusal *Refusal) {
	section, ok := panelSections(blocks)[blockID]
	if !ok {
		return nil, false, InvalidInput(
			apiv3.CodeInvalidField,
			"Only a panel of the deck can be a favorite.",
			"Mark a panel: not a section title nor a content of another panel.",
			apiv3.FieldProblem{Name: "block_id", Problem: "not a panel"},
		)
	}
	placed := favoritesBySection(blocks, marks)
	held := placed[section].BlockID
	if isHeld := held != nil && *held == blockID; isHeld == favorite {
		return marks, false, nil
	}
	mark := FavoriteMark{SectionID: section, ByAgent: byAgent, At: at}
	if favorite {
		mark.BlockID = &blockID
	}
	placed[section] = mark
	next = slices.SortedFunc(maps.Values(placed), func(a, b FavoriteMark) int {
		return cmp.Compare(a.SectionID, b.SectionID)
	})
	return next, true, nil
}

// UnsentFavorites counts the marks no send of the version has told: those set, and
// those removed.
func UnsentFavorites(marks []FavoriteMark, sends []DeckSend, upTo int) (set, removed int) {
	for _, m := range marks {
		switch {
		case !DeckAnswerUnsent(upTo, m.At, sends):
		case m.BlockID == nil:
			removed++
		default:
			set++
		}
	}
	return set, removed
}
