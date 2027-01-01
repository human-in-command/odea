package v3fake

import "odea/shared/apiv3"

func Deck(id int64, title string) apiv3.DeckResponse {
	return apiv3.DeckResponse{ID: id, ThreadID: 88, OriginThreadID: 88, Title: title, IsOrigin: true,
		State: apiv3.DeckStateDraft, Owner: Actor("nexus@host"), CreatedAt: "2026-10-09T18:05:00Z"}
}

func DeckDetail(deck apiv3.DeckResponse, blocks ...apiv3.BlockResponse) apiv3.DeckDetailResponse {
	deck.BlockCount = len(blocks)
	deck.Blocks = &blocks
	return apiv3.DeckDetailResponse{DeckResponse: deck}
}
