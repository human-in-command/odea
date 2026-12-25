package ui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// historyRepo holds questions 1..newest, each in the thread of the same id.
type historyRepo struct {
	newest  int64
	calls   int
	entries []uiports.UIForYouHistoryEntryRow
}

func (r *historyRepo) ListForYouHistoryKeys(_ context.Context, _, from int64, newer bool, limit int) ([]uiports.UIForYouHistoryKey, error) {
	r.calls++
	var out []uiports.UIForYouHistoryKey
	id, step := min(r.newest, from-1), int64(-1)
	if newer {
		id, step = from+1, 1
	}
	for ; id > 0 && id <= r.newest && len(out) < limit; id += step {
		out = append(out, uiports.UIForYouHistoryKey{RequestID: id, ThreadID: id})
	}
	return out, nil
}

func (r *historyRepo) ListForYouHistoryRows(_ context.Context, _ int64, ids []int64, _ time.Time) ([]uiports.UIForYouHistoryRow, error) {
	out := make([]uiports.UIForYouHistoryRow, len(ids))
	for i, id := range ids {
		out[i].MessageID = id
	}
	return out, nil
}

func (r *historyRepo) ListForYouHistoryEntries(_ context.Context, _ int64, _ bool, limit int, _ time.Time) ([]uiports.UIForYouHistoryEntryRow, error) {
	if len(r.entries) > limit {
		return r.entries[:limit], nil
	}
	return r.entries, nil
}

// onlyThreads keeps the threads for which keep is true.
func onlyThreads(keep func(int64) bool) ForYouThreadFilter {
	return func(_ context.Context, ids []int64) (map[int64]bool, error) {
		out := map[int64]bool{}
		for _, id := range ids {
			out[id] = keep(id)
		}
		return out, nil
	}
}

func historyRead(repo *historyRepo, in ForYouHistoryPageInput) ([]int64, ForYouHistoryPage, error) {
	svc := NewService(Stores{ForYouHistory: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	in.UserID = 1
	page, err := svc.ForYouHistory(context.Background(), in)
	ids := []int64{}
	for _, row := range page.Rows {
		ids = append(ids, row.MessageID)
	}
	return ids, page, err
}

func historyPage(t *testing.T, repo *historyRepo, after int64, limit int, visible ForYouThreadFilter) ([]int64, int64) {
	t.Helper()
	ids, page, err := historyRead(repo, ForYouHistoryPageInput{After: after, Limit: limit, Visible: visible})
	if err != nil {
		t.Fatalf("ForYouHistory: %v", err)
	}
	return ids, page.Next
}

func TestForYouHistoryPagesDownToTheFirstQuestion(t *testing.T) {
	repo := &historyRepo{newest: 5}
	var got []int64
	var after int64
	for range 4 {
		ids, next := historyPage(t, repo, after, 2, nil)
		got = append(got, ids...)
		if after = next; next == 0 {
			break
		}
	}
	if want := []int64{5, 4, 3, 2, 1}; !slices.Equal(got, want) || after != 0 {
		t.Fatalf("got %v, last cursor %d, want %v and 0", got, after, want)
	}
}

func TestForYouHistoryHasNoCursorWhenThePageEndsTheHistory(t *testing.T) {
	for name, visible := range map[string]ForYouThreadFilter{
		"last question fills the page": nil,
		"only hidden questions remain": onlyThreads(func(id int64) bool { return id > 1 }),
	} {
		repo := &historyRepo{newest: 3}
		limit := 3
		if visible != nil {
			limit = 2
		}
		if ids, next := historyPage(t, repo, 0, limit, visible); len(ids) != limit || next != 0 {
			t.Errorf("%s: ids %v next %d, want %d ids and no cursor", name, ids, next, limit)
		}
	}
}

func TestForYouHistoryReadsPastBatchesTheFilterEmpties(t *testing.T) {
	repo := &historyRepo{newest: 2*forYouHistoryBatch + 1}
	ids, next := historyPage(t, repo, 0, 50, onlyThreads(func(id int64) bool { return id == 1 }))
	if !slices.Equal(ids, []int64{1}) || next != 0 || repo.calls != 3 {
		t.Fatalf("ids %v next %d calls %d, want [1], 0, 3", ids, next, repo.calls)
	}
}

func TestForYouHistoryStopsAtTheReadBoundWithACursor(t *testing.T) {
	repo := &historyRepo{newest: forYouHistoryMaxBatches*forYouHistoryBatch + 1}
	hidden := onlyThreads(func(id int64) bool { return id == 1 })
	ids, next := historyPage(t, repo, 0, 50, hidden)
	if len(ids) != 0 || next != 2 || repo.calls != forYouHistoryMaxBatches {
		t.Fatalf("ids %v next %d calls %d, want none, 2, %d", ids, next, repo.calls, forYouHistoryMaxBatches)
	}
	if ids, next = historyPage(t, repo, next, 50, hidden); !slices.Equal(ids, []int64{1}) || next != 0 {
		t.Fatalf("second call: ids %v next %d, want [1] and no cursor", ids, next)
	}
}

func TestForYouHistoryReadsInBothDirections(t *testing.T) {
	for name, tc := range map[string]struct {
		in             ForYouHistoryPageInput
		want           []int64
		previous, next int64
	}{
		"newest page":          {ForYouHistoryPageInput{Limit: 3}, []int64{9, 8, 7}, 0, 7},
		"older":                {ForYouHistoryPageInput{After: 7, Limit: 3}, []int64{6, 5, 4}, 6, 4},
		"oldest":               {ForYouHistoryPageInput{After: 4, Limit: 3}, []int64{3, 2, 1}, 3, 0},
		"newer":                {ForYouHistoryPageInput{Before: 3, Limit: 3}, []int64{6, 5, 4}, 6, 4},
		"up to the newest":     {ForYouHistoryPageInput{Before: 6, Limit: 3}, []int64{9, 8, 7}, 0, 7},
		"around":               {ForYouHistoryPageInput{Around: 5, Limit: 3}, []int64{6, 5, 4}, 6, 4},
		"around the newest":    {ForYouHistoryPageInput{Around: 9, Limit: 3}, []int64{9, 8, 7}, 0, 7},
		"around the oldest":    {ForYouHistoryPageInput{Around: 1, Limit: 3}, []int64{2, 1}, 2, 0},
		"around, one question": {ForYouHistoryPageInput{Around: 5, Limit: 1}, []int64{5}, 5, 5},
	} {
		ids, page, err := historyRead(&historyRepo{newest: 9}, tc.in)
		if err != nil || !slices.Equal(ids, tc.want) || page.Previous != tc.previous || page.Next != tc.next {
			t.Errorf("%s: ids %v previous %d next %d err %v, want %v, %d, %d", name, ids, page.Previous, page.Next, err, tc.want, tc.previous, tc.next)
		}
	}
}

func TestForYouHistoryAroundAppliesTheSpaceFilter(t *testing.T) {
	odd := onlyThreads(func(id int64) bool { return id%2 == 1 })
	ids, page, err := historyRead(&historyRepo{newest: 9}, ForYouHistoryPageInput{Around: 5, Limit: 3, Visible: odd})
	if err != nil || !slices.Equal(ids, []int64{7, 5, 3}) || page.Previous != 7 || page.Next != 3 {
		t.Fatalf("ids %v previous %d next %d err %v, want [7 5 3], 7, 3", ids, page.Previous, page.Next, err)
	}
	for name, around := range map[string]int64{"hidden by the filter": 4, "unknown": 12} {
		if _, _, err := historyRead(&historyRepo{newest: 9}, ForYouHistoryPageInput{Around: around, Limit: 3, Visible: odd}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: err %v, want not found", name, err)
		}
	}
}

func TestForYouHistoryFailsWhenTheSpaceFilterCannotJudge(t *testing.T) {
	unreadable := errors.New("projects could not be read")
	failing := func(context.Context, []int64) (map[int64]bool, error) { return nil, unreadable }
	for name, in := range map[string]ForYouHistoryPageInput{
		"older":  {Limit: 3, Visible: failing},
		"newer":  {Before: 3, Limit: 3, Visible: failing},
		"around": {Around: 5, Limit: 3, Visible: failing},
	} {
		if _, _, err := historyRead(&historyRepo{newest: 9}, in); !errors.Is(err, unreadable) {
			t.Errorf("%s: err %v, want the read failure", name, err)
		}
	}
}

func TestForYouHistoryEntriesFilteredBySpaceOnFirstPageOnly(t *testing.T) {
	t1, t2 := int64(1), int64(2)
	repo := &historyRepo{
		newest: 3,
		entries: []uiports.UIForYouHistoryEntryRow{
			{ID: 10, ThreadID: &t1},
			{ID: 11, ThreadID: &t2},
			{ID: 12, ThreadID: nil}, // account-wide entry has no thread
		},
	}
	svc := NewService(Stores{ForYouHistory: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	page, err := svc.ForYouHistory(context.Background(), ForYouHistoryPageInput{
		UserID:  1,
		Limit:   10,
		Visible: onlyThreads(func(id int64) bool { return id == 1 }),
	})
	if err != nil {
		t.Fatalf("ForYouHistory: %v", err)
	}
	if len(page.Entries) != 2 || page.Entries[0].ID != 10 || page.Entries[1].ID != 12 {
		t.Fatalf("entries = %+v, want IDs 10 and 12", page.Entries)
	}
	older, err := svc.ForYouHistory(context.Background(), ForYouHistoryPageInput{UserID: 1, After: 2, Limit: 10})
	if err != nil {
		t.Fatalf("older ForYouHistory: %v", err)
	}
	if len(older.Entries) != 0 {
		t.Fatalf("older page entries = %+v, want none", older.Entries)
	}
}

func TestForYouHistoryHidesLifecycleSlugsFromPermissionSummaries(t *testing.T) {
	const reason = "Read the build log of the release job"
	entries := []uiports.UIForYouHistoryEntryRow{
		{ID: 1, Kind: apiv3.ForYouHistoryKindPermission, Summary: "answered_elsewhere"},
		{ID: 2, Kind: apiv3.ForYouHistoryKindPermission, Summary: "withdrawn"},
		{ID: 3, Kind: apiv3.ForYouHistoryKindPermission, Summary: "cancelled"},
		{ID: 4, Kind: apiv3.ForYouHistoryKindPermission, Summary: "expired"},
		{ID: 5, Kind: apiv3.ForYouHistoryKindPermission, Summary: "session_ended"},
		{ID: 6, Kind: apiv3.ForYouHistoryKindPermission, Summary: reason},
		{ID: 7, Kind: apiv3.ForYouHistoryKindLaunchConsent, Summary: "expired"},
	}
	_, page, err := historyRead(&historyRepo{newest: 1, entries: entries}, ForYouHistoryPageInput{Limit: 10})
	if err != nil {
		t.Fatalf("ForYouHistory: %v", err)
	}
	want := []string{"", "", "", "", "", reason, "expired"}
	if len(page.Entries) != len(want) {
		t.Fatalf("entries = %+v, want %d entries", page.Entries, len(want))
	}
	for i, e := range page.Entries {
		if e.Summary != want[i] {
			t.Errorf("entry %d summary = %q, want %q", e.ID, e.Summary, want[i])
		}
	}
}
