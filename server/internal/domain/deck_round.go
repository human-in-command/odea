package domain

import "time"

// DeckRoundRemarks returns the remarks that belong to the next feedback of a deck:
// the ones written after its last feedback gesture, in their order. Without a
// gesture, every remark belongs to the round.
func DeckRoundRemarks(remarks []BlockRemark, lastFeedbackAt *time.Time) []BlockRemark {
	out := make([]BlockRemark, 0, len(remarks))
	for _, rm := range remarks {
		if lastFeedbackAt == nil || rm.At.After(*lastFeedbackAt) {
			out = append(out, rm)
		}
	}
	return out
}
