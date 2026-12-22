package memory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// Search finds threads, messages, documents and decisions an actor may read.
type Search struct {
	memory  *Service
	scope   memoryports.ThreadScope
	store   memoryports.SearchStore
	timeout time.Duration
}

// NewSearch creates a Search that checks access and reads decisions through
// memory, looks into the threads of scope and finds its results in store.
func NewSearch(memory *Service, scope memoryports.ThreadScope, store memoryports.SearchStore) *Search {
	return &Search{memory: memory, scope: scope, store: store, timeout: domain.MemorySearchTimeout}
}

// SearchOutcome is a page, and the access checks that failed while making it:
// what they covered was left out of the page.
type SearchOutcome struct {
	Page         domain.MemorySearchPage
	AccessFailed error
}

// Find returns one page of what actor may read that matches in. The store
// narrows the search to the threads of the actor; the access to each thread
// found is then checked again, and what fails the check is left out. A page
// may therefore be short, or empty, while another follows. It marks nothing
// as read.
func (s *Search) Find(ctx context.Context, actor domain.Actor, in domain.MemorySearchInput) (SearchOutcome, error) {
	if ref := domain.CheckMemorySearchActor(actor); ref != nil {
		return SearchOutcome{}, ref
	}
	query, ref := domain.BuildMemorySearchQuery(in)
	if ref != nil {
		return SearchOutcome{}, ref
	}
	bounded, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	out, err := s.find(bounded, actor, query)
	// The deadline is checked even without an error: an access check cut short
	// leaves its results out, and that page would lie.
	if ctx.Err() == nil && errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return SearchOutcome{}, domain.MemorySearchTooBroad()
	}
	return out, err
}

func (s *Search) find(ctx context.Context, actor domain.Actor, query domain.MemorySearchQuery) (SearchOutcome, error) {
	wide := query
	wide.Limit = query.Limit + 1
	base := memoryports.SearchScope{}
	if actor.Kind == domain.ActorSession {
		base.AgentID, base.SessionID = actor.AgentID, actor.SessionID
	}
	if query.Project != "" {
		ids, err := s.store.ProjectSessionIDs(ctx, actor.UserID, query.Project)
		if err != nil {
			return SearchOutcome{}, fmt.Errorf("sessions of the searched project: %w", err)
		}
		base.ByProject, base.ProjectSessionIDs = true, ids
	}
	found, err := s.candidates(ctx, actor, base, wide)
	if err != nil {
		return SearchOutcome{}, err
	}
	page := domain.MemorySearchPage{Terms: query.Terms}
	if len(found) > query.Limit {
		found = found[:query.Limit]
		next := found[len(found)-1].Cursor()
		page.Next = &next
	}
	check := accessCheck{memory: s.memory, actor: actor, known: map[int64]domain.ThreadReadAccess{}}
	for _, m := range found {
		// The decisions source holds its own rule, wider than reading the
		// thread: its answer is final.
		if m.Kind == domain.MemoryResultKindDecision || m.ReadableBy(actor, check.of(ctx, m.ThreadID)) {
			page.Matches = append(page.Matches, m)
		}
	}
	if page.Joinable, err = s.joinable(ctx, actor, base, query, &check); err != nil {
		return SearchOutcome{}, err
	}
	return SearchOutcome{Page: page, AccessFailed: check.failed}, nil
}

// candidates returns what the search found, access not checked yet, in order.
func (s *Search) candidates(ctx context.Context, actor domain.Actor, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	var found []domain.MemoryMatch
	if query.Scope != domain.MemorySearchScopeDecisions {
		ids, err := s.scope.ListedThreadIDs(ctx, actor)
		if err != nil {
			return nil, fmt.Errorf("threads to search: %w", err)
		}
		scope.ThreadIDs = ids
		if found, err = s.store.FindMatches(ctx, scope, query); err != nil {
			return nil, err
		}
	}
	if query.Scope == domain.MemorySearchScopeDecisions || query.Scope == "" {
		decisions, err := s.decisions(ctx, actor, query)
		if err != nil {
			return nil, err
		}
		found = append(found, decisions...)
	}
	domain.SortMemoryMatches(found)
	return found, nil
}

// decisions returns the decisions found, each with the subject of its thread.
func (s *Search) decisions(ctx context.Context, actor domain.Actor, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	if s.memory == nil || s.memory.decisions == nil {
		return nil, errors.New("memory search has no decision source")
	}
	list, err := s.memory.decisions.SearchDecisions(ctx, actor, query)
	if err != nil {
		return nil, fmt.Errorf("search decisions: %w", err)
	}
	if len(list) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(list))
	for _, d := range list {
		ids = append(ids, d.ThreadID)
	}
	subjects, err := s.store.ThreadSubjects(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]domain.MemoryMatch, 0, len(list))
	for _, d := range list {
		m := domain.MemoryMatchFromDecision(d)
		m.ThreadSubject = subjects[d.ThreadID]
		out = append(out, m)
	}
	return out, nil
}

// joinable returns, on the first page of a session, the threads open to all it
// is not in where the search found something.
func (s *Search) joinable(ctx context.Context, actor domain.Actor, scope memoryports.SearchScope, query domain.MemorySearchQuery, check *accessCheck) ([]domain.MemoryJoinable, error) {
	if actor.Kind != domain.ActorSession || query.Before != nil || query.Scope == domain.MemorySearchScopeDecisions {
		return nil, nil
	}
	ids, err := s.scope.OwnerThreadIDs(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("threads to join: %w", err)
	}
	scope.ThreadIDs = ids
	counted, err := s.store.CountJoinable(ctx, scope, query)
	if err != nil {
		return nil, err
	}
	var out []domain.MemoryJoinable
	for _, j := range counted {
		if check.of(ctx, j.ThreadID).Level == domain.ThreadReadFree {
			out = append(out, j)
		}
	}
	return out, nil
}

// accessCheck asks once for the access to each thread. An error answers none,
// and is kept.
type accessCheck struct {
	memory *Service
	actor  domain.Actor
	known  map[int64]domain.ThreadReadAccess
	failed error
}

func (c *accessCheck) of(ctx context.Context, threadID int64) domain.ThreadReadAccess {
	if got, ok := c.known[threadID]; ok {
		return got
	}
	got, err := c.memory.Access(ctx, c.actor, threadID)
	if err != nil {
		c.failed = errors.Join(c.failed, err)
	}
	c.known[threadID] = got
	return got
}
