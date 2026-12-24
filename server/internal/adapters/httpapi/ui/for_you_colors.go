package ui

import (
	"context"

	"odea/server/internal/domain"
)

func (h *Handler) paintForYouQuestions(ctx context.Context, userID int64, questions ...*ForYouQuestionJSON) {
	if userID <= 0 || len(questions) == 0 {
		return
	}
	slots, colors := h.loadRepoColorSlots(ctx, userID)
	applyRepoColors(slots, colors, questions...)
}

func applyRepoColors(slots map[string]int, colors map[string]string, questions ...*ForYouQuestionJSON) {
	for _, q := range questions {
		if q.AuthorRepo == nil || *q.AuthorRepo == "" || *q.AuthorRepo == "aucun" {
			continue
		}
		slot, recorded := slots[*q.AuthorRepo]
		if !recorded {
			slot = domain.RepoColorSlotFromKey(*q.AuthorRepo)
		}
		q.ColorSlot, q.ColorHex = &slot, colors[*q.AuthorRepo]
	}
}

func questionRefs(questions []ForYouQuestionJSON) []*ForYouQuestionJSON {
	out := make([]*ForYouQuestionJSON, len(questions))
	for i := range questions {
		out[i] = &questions[i]
	}
	return out
}
