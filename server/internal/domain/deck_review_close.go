package domain

// DeckReviewClose returns the round that a human's feedback or review exit closes,
// and the state the deck takes after it. The closed round is the one the human reads
// (see DeckRoundForHuman), never below 1. A draft at round 2 or later has its own
// round still in progress, so the close keeps the deck in "draft": that round is
// delivered later as usual. Every other state becomes "reviewed", as before (#1900).
func DeckReviewClose(state string, round int) (int, string) {
	closed := DeckRoundForHuman(state, round, round)
	if closed <= 0 {
		closed = 1
	}
	next := "reviewed"
	if state == "draft" && round > 1 {
		next = "draft"
	}
	return closed, next
}

func DeckHumanReview(state string, round int, answered bool) (string, *int) {
	closed, next := DeckReviewClose(state, round)
	if !answered {
		return next, nil
	}
	return next, &closed
}
