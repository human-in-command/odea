package content

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

// blockVersionSnapshot holds the fields of a historical block_versions row
// needed to surface a superseded verdict and previous content for inline diff.
type blockVersionSnapshot struct {
	Version int
	Status  *string
	Content *string
}

// derivePreviousVerdictAndContent inspects historical versions of a block
// (sorted newest-first) and returns:
//   - prevVerdict: {"status": ..., "version": ...} when the block's current
//     status is undecided (nil / "" / "to_review" / "a_voir") and an earlier
//     version had a recorded verdict.
//   - prevContent: the content of that previously decided version (or the most
//     recent earlier version whose content differs from currentContent) so the
//     UI can render an inline diff.
func derivePreviousVerdictAndContent(
	currentVersion int,
	currentStatus string,
	currentContent string,
	historyDesc []blockVersionSnapshot,
) (prevVerdict *blockPreviousVerdictResponse, prevContent *string) {
	curStatusPtr := &currentStatus
	if currentStatus == "" {
		curStatusPtr = nil
	}
	curDecided := domain.IsBlockDecided(curStatusPtr)

	for _, h := range historyDesc {
		if h.Version >= currentVersion {
			continue
		}
		if !curDecided && prevVerdict == nil && domain.IsBlockDecided(h.Status) {
			prevVerdict = &blockPreviousVerdictResponse{
				Status:  *h.Status,
				Version: h.Version,
			}
			if h.Content != nil && *h.Content != currentContent {
				cp := *h.Content
				prevContent = &cp
			}
		}
		if prevContent == nil && h.Content != nil && *h.Content != currentContent {
			cp := *h.Content
			prevContent = &cp
		}
		if (curDecided || prevVerdict != nil) && prevContent != nil {
			break
		}
	}
	return prevVerdict, prevContent
}

// EnrichBlocksWithPreviousVerdicts attaches previous_verdict and
// previous_content to serialized blocks in a batch query.
func EnrichBlocksWithPreviousVerdicts(ctx context.Context, svc *contentapp.Service, blocks []BlockResponse) {
	if svc == nil || len(blocks) == 0 {
		return
	}
	var ids []int64
	for _, b := range blocks {
		if b.Version <= 1 {
			continue
		}
		if b.ID > 0 {
			ids = append(ids, b.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	snapsByBlock, err := svc.ListBlockVersionSnapshots(ctx, ids)
	if err != nil {
		return
	}
	for i := range blocks {
		b := &blocks[i]
		snaps := snapsByBlock[b.ID]
		if len(snaps) == 0 {
			continue
		}
		hist := make([]blockVersionSnapshot, len(snaps))
		for j, s := range snaps {
			hist[j] = blockVersionSnapshot{
				Version: s.Version,
				Status:  s.Status,
				Content: s.Content,
			}
		}
		prevVerdict, prevContent := derivePreviousVerdictAndContent(b.Version, httpx.DerefStrPtr(b.Status), httpx.DerefStrPtr(b.Content), hist)
		if prevVerdict != nil {
			b.PreviousVerdict = prevVerdict
		}
		if prevContent != nil {
			b.PreviousContent = prevContent
		}
	}
}

func (h *Handler) EnrichBlocksWithPreviousVerdicts(ctx context.Context, blocks []BlockResponse) {
	EnrichBlocksWithPreviousVerdicts(ctx, h.deps.Content, blocks)
}
