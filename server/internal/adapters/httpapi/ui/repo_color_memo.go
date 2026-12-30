package ui

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

type repoColorMemoKey struct{}

type repoColorMemo struct {
	byUser map[int64][]uiports.UIRepoColorSlot
}

// withRepoColorMemo returns a context under which a user's repository colors are read
// successfully at most once.
func withRepoColorMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, repoColorMemoKey{}, &repoColorMemo{byUser: map[int64][]uiports.UIRepoColorSlot{}})
}

func (h *Handler) repoColorRows(ctx context.Context, userID int64) ([]uiports.UIRepoColorSlot, error) {
	memo, _ := ctx.Value(repoColorMemoKey{}).(*repoColorMemo)
	if memo != nil {
		if rows, ok := memo.byUser[userID]; ok {
			return rows, nil
		}
	}
	rows, err := h.deps.UI.ListRepoColorSlots(ctx, userID)
	if err == nil && memo != nil {
		memo.byUser[userID] = rows
	}
	return rows, err
}

func seedRepoColorMemo(ctx context.Context, userID int64, rows []uiports.UIRepoColorSlot) {
	if memo, ok := ctx.Value(repoColorMemoKey{}).(*repoColorMemo); ok {
		memo.byUser[userID] = rows
	}
}
