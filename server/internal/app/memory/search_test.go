package memory

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/shared/apiv3"
)

type threadAccessByID map[int64]domain.ThreadReadAccess

var errAccess = errors.New("storage down")

// ThreadReadAccess fails for a thread the map does not hold.
func (a threadAccessByID) ThreadReadAccess(_ context.Context, _ domain.Actor, id int64) (domain.ThreadReadAccess, error) {
	got, ok := a[id]
	if !ok {
		return domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}, errAccess
	}
	return got, nil
}

type fakeScope struct{}

func (fakeScope) ListedThreadIDs(context.Context, domain.Actor) ([]int64, error) {
	return []int64{1, 2}, nil
}

func (fakeScope) OwnerThreadIDs(context.Context, domain.Actor) ([]int64, error) {
	return []int64{1, 2, 3, 4}, nil
}

type fakeStore struct {
	matches  []domain.MemoryMatch
	joinable []domain.MemoryJoinable
	block    bool
	scope    memoryports.SearchScope
	calls    []string
}

func (f *fakeStore) FindMatches(ctx context.Context, scope memoryports.SearchScope, q domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	f.calls, f.scope = append(f.calls, "find"), scope
	if f.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.matches[:min(len(f.matches), q.Limit)], nil
}

func (f *fakeStore) CountJoinable(context.Context, memoryports.SearchScope, domain.MemorySearchQuery) ([]domain.MemoryJoinable, error) {
	f.calls = append(f.calls, "count")
	return f.joinable, nil
}

func (f *fakeStore) ThreadSubjects(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{9: "Elsewhere"}, nil
}

func (f *fakeStore) ProjectSessionIDs(context.Context, int64, string) ([]int64, error) {
	return []int64{70}, nil
}

type fakeDecisions struct {
	memoryports.DecisionSource
	found []domain.MemoryDecision
	limit int
}

func (f *fakeDecisions) SearchDecisions(_ context.Context, _ domain.Actor, q domain.MemorySearchQuery) ([]domain.MemoryDecision, error) {
	f.limit = q.Limit
	return f.found, nil
}

var (
	searchDay     = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	searchSession = domain.Actor{Kind: domain.ActorSession, UserID: 5, AgentID: 6, SessionID: 7}
)

func foundMessage(id, thread int64) domain.MemoryMatch {
	return domain.MemoryMatch{Kind: domain.MemoryResultKindMessage, ID: id, ThreadID: thread, At: searchDay.Add(time.Duration(id) * time.Minute)}
}

func pageIDs(page domain.MemorySearchPage) []int64 {
	ids := []int64{}
	for _, m := range page.Matches {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestSearchRefusesCallersWithoutAReading(t *testing.T) {
	t.Parallel()
	for kind, want := range map[domain.ActorKind]apiv3.RefusalCode{
		domain.ActorMachine: apiv3.CodeSessionRequired,
		domain.ActorGateway: apiv3.CodeAccessDenied,
	} {
		store := &fakeStore{}
		_, err := NewSearch(NewService(nil, nil), fakeScope{}, store).
			Find(context.Background(), domain.Actor{Kind: kind}, domain.MemorySearchInput{Text: "bilan"})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != want || len(store.calls) != 0 {
			t.Errorf("%s: err %v, store calls %v, want refusal %s before any read", kind, err, store.calls, want)
		}
	}
}

func TestSearchChecksEachThreadAgainAndDropsOnDoubt(t *testing.T) {
	t.Parallel()
	store := &fakeStore{matches: []domain.MemoryMatch{
		foundMessage(40, 1), foundMessage(30, 2), foundMessage(20, 8), foundMessage(10, 3), foundMessage(5, 1),
	}}
	access := threadAccessByID{
		1: {Level: domain.ThreadReadParticipant, ReadsFrom: 6},
		2: {Level: domain.ThreadReadParticipant},
		3: {Level: domain.ThreadReadFree},
	}
	out, err := NewSearch(NewService(access, &fakeDecisions{}), fakeScope{}, store).
		Find(context.Background(), searchSession, domain.MemorySearchInput{Text: "bilan"})
	if err != nil {
		t.Fatal(err)
	}
	if got := pageIDs(out.Page); !slices.Equal(got, []int64{40, 30}) {
		t.Errorf("results = %v: the free thread, the failed check and the message before the read point must be out", got)
	}
	if !errors.Is(out.AccessFailed, errAccess) {
		t.Errorf("AccessFailed = %v, want the failed check", out.AccessFailed)
	}
	if store.scope.AgentID != 6 || store.scope.SessionID != 7 || !slices.Equal(store.scope.ThreadIDs, []int64{1, 2}) {
		t.Errorf("scope = %+v", store.scope)
	}
}

func TestSearchShowsJoinableThreadsOnlyWhenOpenToTheSession(t *testing.T) {
	t.Parallel()
	joinable := []domain.MemoryJoinable{{ThreadID: 3, Matches: 2}, {ThreadID: 4, Matches: 9}, {ThreadID: 8, Matches: 1}}
	access := threadAccessByID{3: {Level: domain.ThreadReadFree}, 4: domain.NoThreadReadAccess()}
	for name, tc := range map[string]struct {
		actor domain.Actor
		in    domain.MemorySearchInput
		want  int
	}{
		"session":            {searchSession, domain.MemorySearchInput{Text: "bilan"}, 1},
		"session, next page": {searchSession, domain.MemorySearchInput{Text: "bilan", Before: "message:5:1000"}, 0},
		"session, decisions": {searchSession, domain.MemorySearchInput{Scope: "decisions"}, 0},
		"human":              {domain.Actor{Kind: domain.ActorOperator, UserID: 5}, domain.MemorySearchInput{Text: "bilan"}, 0},
	} {
		out, err := NewSearch(NewService(access, &fakeDecisions{}), fakeScope{}, &fakeStore{joinable: joinable}).
			Find(context.Background(), tc.actor, tc.in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(out.Page.Joinable) != tc.want || (tc.want == 1 && out.Page.Joinable[0].ThreadID != 3) {
			t.Errorf("%s: joinable = %+v, want %d", name, out.Page.Joinable, tc.want)
		}
	}
}

func TestSearchTrustsTheDecisionSourceAndMergesByDate(t *testing.T) {
	t.Parallel()
	decisions := &fakeDecisions{found: []domain.MemoryDecision{
		{Source: domain.MemoryDecisionSourceCard, ID: 35, ThreadID: 9, At: searchDay.Add(35 * time.Minute), Question: "Which?", Answer: "This one"},
	}}
	store := &fakeStore{matches: []domain.MemoryMatch{foundMessage(40, 1), foundMessage(30, 1)}}
	access := threadAccessByID{1: {Level: domain.ThreadReadParticipant}}
	out, err := NewSearch(NewService(access, decisions), fakeScope{}, store).
		Find(context.Background(), searchSession, domain.MemorySearchInput{Text: "bilan", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := pageIDs(out.Page); !slices.Equal(got, []int64{40, 35}) || out.Page.Matches[1].ThreadSubject != "Elsewhere" {
		t.Errorf("page = %+v", out.Page.Matches)
	}
	if out.AccessFailed != nil {
		t.Errorf("the thread of a decision was checked: %v", out.AccessFailed)
	}
	if out.Page.Next == nil || out.Page.Next.ID != 35 || decisions.limit != 3 {
		t.Errorf("next = %+v, limit asked %d", out.Page.Next, decisions.limit)
	}
}

func TestSearchPageLeftEmptyByTheCheckStillHasItsNext(t *testing.T) {
	t.Parallel()
	store := &fakeStore{matches: []domain.MemoryMatch{foundMessage(40, 4), foundMessage(30, 1)}}
	access := threadAccessByID{1: {Level: domain.ThreadReadParticipant}, 4: domain.NoThreadReadAccess()}
	out, err := NewSearch(NewService(access, nil), fakeScope{}, store).
		Find(context.Background(), searchSession, domain.MemorySearchInput{Text: "bilan", Scope: "messages", Limit: 1})
	if err != nil || len(out.Page.Matches) != 0 || out.Page.Next == nil || out.Page.Next.ID != 40 {
		t.Errorf("page = %+v, err %v; want no result and a next page after 40", out.Page, err)
	}
}

func TestSearchFiltersByProject(t *testing.T) {
	t.Parallel()
	store := &fakeStore{}
	if _, err := NewSearch(NewService(nil, nil), fakeScope{}, store).
		Find(context.Background(), searchSession, domain.MemorySearchInput{Text: "bilan", Scope: "messages", Project: "odea"}); err != nil {
		t.Fatal(err)
	}
	if !store.scope.ByProject || !slices.Equal(store.scope.ProjectSessionIDs, []int64{70}) {
		t.Errorf("scope = %+v", store.scope)
	}
}

func TestSearchTooLongIsTooBroad(t *testing.T) {
	t.Parallel()
	s := NewSearch(NewService(nil, nil), fakeScope{}, &fakeStore{block: true})
	s.timeout = time.Millisecond
	_, err := s.Find(context.Background(), searchSession, domain.MemorySearchInput{Text: "bilan"})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeSearchTooBroad {
		t.Errorf("err = %v, want %s", err, apiv3.CodeSearchTooBroad)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Find(gone, searchSession, domain.MemorySearchInput{Text: "bilan"}); !errors.Is(err, context.Canceled) {
		t.Errorf("caller gone: err = %v, want canceled", err)
	}
}

func TestSearchWithoutDecisionSourceFailsRatherThanAnswerNone(t *testing.T) {
	t.Parallel()
	if _, err := NewSearch(NewService(nil, nil), fakeScope{}, &fakeStore{}).
		Find(context.Background(), searchSession, domain.MemorySearchInput{Scope: "decisions"}); err == nil {
		t.Error("no decision source: want an error, not an empty page")
	}
}
