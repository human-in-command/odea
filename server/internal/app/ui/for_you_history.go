package ui

import (
	"context"
	"fmt"
	"math"
	"slices"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const (
	forYouHistoryBatch = 500
	// forYouHistoryMaxBatches bounds what one call reads when the space filter
	// hides most questions.
	forYouHistoryMaxBatches = 10
	forYouHistoryMinEntries = 100
)

// ForYouHistoryPageInput asks for one page of the question history. At most one
// of After, Before and Around is set; none starts at the newest question.
type ForYouHistoryPageInput struct {
	UserID        int64
	PlatformAdmin bool
	// After asks for the questions older than this one.
	After int64
	// Before asks for the questions newer than this one.
	Before int64
	// Around asks for the page that holds this question.
	Around int64
	Limit  int
	// Visible is the space filter; nil keeps every thread.
	Visible ForYouThreadFilter
}

// ForYouThreadFilter returns the threads a space filter keeps. It fails when a
// thread cannot be judged, so the history never skips a question in silence.
type ForYouThreadFilter func(ctx context.Context, threadIDs []int64) (map[int64]bool, error)

// ForYouHistoryPage is one page of history with non-question entries on page 1.
type ForYouHistoryPage struct {
	Rows    []uiports.UIForYouHistoryRow
	Entries []uiports.UIForYouHistoryEntryRow
	// Next is the After of the older page, Previous the Before of the newer one;
	// zero when nothing is left on that side.
	Next     int64
	Previous int64
}

// ForYouHistory returns one page of question history, plus settled non-question
// entries on the initial page.
func (s *Service) ForYouHistory(ctx context.Context, in ForYouHistoryPageInput) (ForYouHistoryPage, error) {
	ids, out, err := s.forYouHistoryIDs(ctx, in)
	if err != nil {
		return out, err
	}
	if len(ids) > 0 {
		out.Rows, err = s.stores.ForYouHistory.ListForYouHistoryRows(ctx, in.UserID, ids, s.clock.Now().UTC())
		if err != nil {
			return out, fmt.Errorf("read question history rows: %w", err)
		}
	}
	if in.After == 0 && in.Before == 0 && in.Around == 0 {
		entryLimit := max(in.Limit, forYouHistoryMinEntries)
		entries, err := s.stores.ForYouHistory.ListForYouHistoryEntries(ctx, in.UserID, in.PlatformAdmin, entryLimit, s.clock.Now().UTC())
		if err != nil {
			return out, fmt.Errorf("read history entries: %w", err)
		}
		for i := range entries {
			if entries[i].Kind == apiv3.ForYouHistoryKindPermission {
				entries[i].Summary = domain.PermissionHistorySummary(entries[i].Summary)
			}
		}
		entries, err = filterHistoryEntriesByThreads(ctx, entries, in.Visible)
		if err != nil {
			return out, err
		}
		out.Entries = entries
	}
	return out, nil
}

func filterHistoryEntriesByThreads(ctx context.Context, entries []uiports.UIForYouHistoryEntryRow, visible ForYouThreadFilter) ([]uiports.UIForYouHistoryEntryRow, error) {
	if visible == nil || len(entries) == 0 {
		return entries, nil
	}
	seen := make(map[int64]bool, len(entries))
	threadIDs := make([]int64, 0, len(entries))
	for _, e := range entries {
		if e.ThreadID != nil && *e.ThreadID > 0 && !seen[*e.ThreadID] {
			seen[*e.ThreadID] = true
			threadIDs = append(threadIDs, *e.ThreadID)
		}
	}
	if len(threadIDs) == 0 {
		return entries, nil
	}
	shown, err := visible(ctx, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("filter history entries by space: %w", err)
	}
	out := make([]uiports.UIForYouHistoryEntryRow, 0, len(entries))
	for _, e := range entries {
		if e.ThreadID == nil || *e.ThreadID <= 0 || shown[*e.ThreadID] {
			out = append(out, e)
		}
	}
	return out, nil
}

// forYouHistoryIDs selects the questions of a page, newest first, and its cursors.
func (s *Service) forYouHistoryIDs(ctx context.Context, in ForYouHistoryPageInput) ([]int64, ForYouHistoryPage, error) {
	switch {
	case in.Around > 0:
		return s.forYouHistoryAround(ctx, in)
	case in.Before > 0:
		return s.forYouHistoryNewer(ctx, in)
	default:
		return s.forYouHistoryOlder(ctx, in)
	}
}

func (s *Service) forYouHistoryOlder(ctx context.Context, in ForYouHistoryPageInput) ([]int64, ForYouHistoryPage, error) {
	var page ForYouHistoryPage
	from := in.After
	if from <= 0 {
		from = math.MaxInt64
	}
	ids, next, err := s.forYouHistorySide(ctx, in, from, false, in.Limit)
	if err != nil {
		return nil, page, err
	}
	page.Next = next
	if in.After > 0 {
		page.Previous = in.After - 1
		if len(ids) > 0 {
			page.Previous = ids[0]
		}
	}
	return ids, page, nil
}

func (s *Service) forYouHistoryNewer(ctx context.Context, in ForYouHistoryPageInput) ([]int64, ForYouHistoryPage, error) {
	var page ForYouHistoryPage
	ids, previous, err := s.forYouHistorySide(ctx, in, in.Before, true, in.Limit)
	if err != nil {
		return nil, page, err
	}
	slices.Reverse(ids)
	page.Previous, page.Next = previous, in.Before+1
	if len(ids) > 0 {
		page.Next = ids[len(ids)-1]
	}
	return ids, page, nil
}

// forYouHistoryAround puts the question Around in the middle of its page. A
// question the person cannot see, or that the space filter hides, is not found.
func (s *Service) forYouHistoryAround(ctx context.Context, in ForYouHistoryPageInput) ([]int64, ForYouHistoryPage, error) {
	var page ForYouHistoryPage
	// The newest question under Around+1 is Around itself, when visible.
	keys, err := s.stores.ForYouHistory.ListForYouHistoryKeys(ctx, in.UserID, in.Around+1, false, 1)
	if err != nil {
		return nil, page, fmt.Errorf("read question %d of the history: %w", in.Around, err)
	}
	shown, err := visibleHistoryKeys(ctx, keys, in.Visible)
	if err != nil {
		return nil, page, err
	}
	if len(shown) == 0 || shown[0].RequestID != in.Around {
		return nil, page, domain.NotFound(apiv3.CodeNotFound, "Question was not found.", "Verify the around parameter.")
	}
	newer, previous, err := s.forYouHistorySide(ctx, in, in.Around, true, (in.Limit-1)/2)
	if err != nil {
		return nil, page, err
	}
	older, next, err := s.forYouHistorySide(ctx, in, in.Around, false, in.Limit-1-len(newer))
	if err != nil {
		return nil, page, err
	}
	slices.Reverse(newer)
	page.Previous, page.Next = previous, next
	return append(append(newer, in.Around), older...), page, nil
}

// forYouHistorySide collects at most limit visible questions on one side of
// from, nearest first. The cursor is where to read on, zero when that side holds
// nothing more.
func (s *Service) forYouHistorySide(ctx context.Context, in ForYouHistoryPageInput, from int64, newer bool, limit int) ([]int64, int64, error) {
	ids := make([]int64, 0, limit)
	cursor := from
	for range forYouHistoryMaxBatches {
		keys, err := s.stores.ForYouHistory.ListForYouHistoryKeys(ctx, in.UserID, cursor, newer, forYouHistoryBatch)
		if err != nil {
			return nil, 0, fmt.Errorf("read question history: %w", err)
		}
		if len(keys) == 0 {
			return ids, 0, nil
		}
		cursor = keys[len(keys)-1].RequestID
		last := len(keys) < forYouHistoryBatch
		kept, err := visibleHistoryKeys(ctx, keys, in.Visible)
		if err != nil {
			return nil, 0, err
		}
		room := limit - len(ids)
		for _, k := range kept[:min(room, len(kept))] {
			ids = append(ids, k.RequestID)
		}
		if len(ids) == limit {
			switch {
			case len(kept) <= room && last:
				return ids, 0, nil
			case len(ids) == 0:
				return ids, from, nil
			default:
				return ids, ids[len(ids)-1], nil
			}
		}
		if last {
			return ids, 0, nil
		}
	}
	return ids, cursor, nil
}

func visibleHistoryKeys(ctx context.Context, keys []uiports.UIForYouHistoryKey, visible ForYouThreadFilter) ([]uiports.UIForYouHistoryKey, error) {
	if visible == nil || len(keys) == 0 {
		return keys, nil
	}
	seen := make(map[int64]bool, len(keys))
	threadIDs := make([]int64, 0, len(keys))
	for _, k := range keys {
		if !seen[k.ThreadID] {
			seen[k.ThreadID] = true
			threadIDs = append(threadIDs, k.ThreadID)
		}
	}
	shown, err := visible(ctx, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("filter question history by space: %w", err)
	}
	out := make([]uiports.UIForYouHistoryKey, 0, len(keys))
	for _, k := range keys {
		if shown[k.ThreadID] {
			out = append(out, k)
		}
	}
	return out, nil
}
