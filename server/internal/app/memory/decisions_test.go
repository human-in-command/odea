package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

const (
	viewerUser     = int64(1)
	survivor       = int64(100)
	mergedProject  = int64(101)
	otherProject   = int64(200)
	viewerSession  = int64(50)
	ownFreeThread  = int64(2)
	inviteThread   = int64(3)
	joinedThread   = int64(1)
	teamFreeThread = int64(4)
)

var t0 = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

type accessMap map[int64]domain.ThreadReadAccess

func (m accessMap) ThreadReadAccess(_ context.Context, _ domain.Actor, threadID int64) (domain.ThreadReadAccess, error) {
	if a, ok := m[threadID]; ok {
		return a, nil
	}
	return domain.NoThreadReadAccess(), nil
}

type fakeRecords struct {
	records []memoryports.DecisionRecord // most recent first
	err     error
}

func (f fakeRecords) ListDecisionRecords(_ context.Context, filter memoryports.DecisionFilter) ([]memoryports.DecisionRecord, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []memoryports.DecisionRecord
	skipping := filter.After != nil
	for _, r := range f.records {
		if skipping {
			skipping = recordKey(r).ID != filter.After.ID
			continue
		}
		thread := int64(0)
		if r.Card != nil {
			thread = r.Card.ThreadID
		} else {
			thread = r.Register.ThreadID
		}
		if (filter.ThreadID != 0 && thread != filter.ThreadID) || thread == filter.ExcludeThreadID {
			continue
		}
		if out = append(out, r); len(out) == filter.Limit {
			break
		}
	}
	return out, nil
}

func (fakeRecords) SessionProject(context.Context, int64) (domain.SessionProjectInput, error) {
	id := survivor
	return domain.SessionProjectInput{RepositoryID: &id}, nil
}

func (fakeRecords) Projects(context.Context, int64) (*domain.ProjectIndex, error) {
	into := survivor
	return domain.NewProjectIndex([]domain.ProjectIndexRepo{
		{ID: survivor, DisplayName: "widget", CanonicalKey: "forge.test/acme/widget"},
		{ID: mergedProject, DisplayName: "old-widget", CanonicalKey: "forge.test/acme/old-widget", MergedIntoID: &into},
		{ID: otherProject, DisplayName: "gadget", CanonicalKey: "forge.test/acme/gadget"},
	}, nil, nil, nil), nil
}

func card(id, thread, project int64, answer string) memoryports.DecisionRecord {
	at := t0.Add(time.Duration(id) * time.Second)
	owner := viewerUser
	return memoryports.DecisionRecord{
		Card:              &domain.MemoryCard{MessageID: id, ThreadID: thread, Question: "which?", AnswerText: answer, AnsweredAt: &at},
		ThreadScope:       domain.ThreadScopePersonal,
		ThreadOwnerUserID: owner,
		Project:           domain.SessionProjectInput{RepositoryID: &project},
		PosterUserID:      owner,
	}
}

func decisionIDs(ds []domain.MemoryDecision) []int64 {
	ids := []int64{}
	for _, d := range ds {
		ids = append(ids, d.ID)
	}
	return ids
}

func sameIDs(t *testing.T, got []domain.MemoryDecision, want ...int64) {
	t.Helper()
	ids := decisionIDs(got)
	if len(ids) != len(want) {
		t.Fatalf("got decisions %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("got decisions %v, want %v", ids, want)
		}
	}
}

func testSource(records ...memoryports.DecisionRecord) (*Decisions, domain.Actor) {
	access := accessMap{
		joinedThread:   {Level: domain.ThreadReadParticipant},
		ownFreeThread:  {Level: domain.ThreadReadFree},
		teamFreeThread: {Level: domain.ThreadReadFree},
	}
	return NewDecisions(access, fakeRecords{records: records}),
		domain.Actor{Kind: domain.ActorSession, UserID: viewerUser, SessionID: viewerSession}
}

func TestDecisionSourceVisibility(t *testing.T) {
	team := card(5, teamFreeThread, survivor, "team")
	team.ThreadScope, team.ThreadOwnerUserID = domain.ThreadScopeTeam, 0
	closed := card(4, joinedThread, survivor, "closed")
	closed.Card.WithdrawnAt = closed.Card.AnsweredAt
	long := strings.Repeat("x", 900)
	source, actor := testSource(
		card(9, inviteThread, survivor, "invite"),
		card(8, ownFreeThread, mergedProject, "merged"),
		card(7, ownFreeThread, otherProject, "elsewhere"),
		card(6, joinedThread, otherProject, long),
		team,
		closed,
	)

	got, err := source.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 8, 6)
	if got[1].Answer != long {
		t.Errorf("a written answer must be returned whole, got %d characters", len(got[1].Answer))
	}

	got, err = source.ProjectDecisions(context.Background(), actor, joinedThread, 5)
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 8)

	got, err = source.ThreadDecisions(context.Background(), actor, inviteThread, 5)
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got)

	got, err = source.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 10, Project: "gadget"})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 6)
}

func TestDecisionSourcePagesPastHiddenRecords(t *testing.T) {
	var records []memoryports.DecisionRecord
	for id := int64(decisionBatch + 3); id > 3; id-- {
		records = append(records, card(id, inviteThread, survivor, "hidden"))
	}
	records = append(records, card(3, joinedThread, survivor, "c"), card(2, joinedThread, survivor, "b"), card(1, joinedThread, survivor, "a"))
	source, actor := testSource(records...)

	got, err := source.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 3, 2)

	before := &domain.MemoryCursor{At: got[1].At, Kind: domain.MemoryResultKindDecision, ID: 2}
	got, err = source.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 2, Before: before})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 1)
}

func TestDecisionSourceFailsClosed(t *testing.T) {
	boom := errors.New("boom")
	source := NewDecisions(accessMap{}, fakeRecords{err: boom})
	actor := domain.Actor{Kind: domain.ActorSession, UserID: viewerUser, SessionID: viewerSession}
	if _, err := source.ThreadDecisions(context.Background(), actor, joinedThread, 5); !errors.Is(err, boom) {
		t.Errorf("a read error must be returned, got %v", err)
	}
	source, _ = testSource(card(1, joinedThread, survivor, "a"))
	got, err := source.ThreadDecisions(context.Background(), domain.Actor{Kind: domain.ActorMachine, UserID: viewerUser}, joinedThread, 5)
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got)
}

func TestDecisionSourceReadsFromHidesUnlinkedRegisterEntries(t *testing.T) {
	reg := func(id, msgID int64, text string) memoryports.DecisionRecord {
		return memoryports.DecisionRecord{
			RegisterMessageID: msgID,
			Register: &domain.MemoryRegisterEntry{
				ID: id, ThreadID: joinedThread, Kind: domain.DecisionKindDecision,
				Text: text, At: t0.Add(time.Duration(id) * time.Second),
			},
			ThreadScope:       domain.ThreadScopePersonal,
			ThreadOwnerUserID: viewerUser,
		}
	}
	records := fakeRecords{records: []memoryports.DecisionRecord{
		reg(3, 20, "after read point"),
		reg(2, 5, "before read point"),
		reg(1, 0, "unlinked register line"),
	}}
	actor := domain.Actor{Kind: domain.ActorSession, UserID: viewerUser, SessionID: viewerSession}

	withReadPoint := NewDecisions(accessMap{
		joinedThread: {Level: domain.ThreadReadParticipant, ReadsFrom: 10},
	}, records)
	got, err := withReadPoint.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 3)

	fullRead := NewDecisions(accessMap{
		joinedThread: {Level: domain.ThreadReadParticipant, ReadsFrom: 0},
	}, records)
	got, err = fullRead.SearchDecisions(context.Background(), actor, domain.MemorySearchQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	sameIDs(t, got, 3, 2, 1)
}
