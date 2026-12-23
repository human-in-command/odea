// Package testattach is an in-memory store for the deck attachment path of the
// content service, for tests that need no database: one origin deck, the
// participants of the threads, and the links and system lines written. It
// imports no application package, so the content tests can use it.
package testattach

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

// Fixture holds what the attachment reads and what it writes.
type Fixture struct {
	// DeckID is the deck every document reference resolves to.
	DeckID int64
	// Deck is the policy of that deck and of its origin thread.
	Deck contentports.DeckPolicyInfo
	// Threads are the policies of the target threads, by ID.
	Threads map[int64]domain.ThreadDeckPolicy
	// Members are the agents participating in each thread, by thread ID.
	Members map[int64]map[int64]bool
	// Links are the attachments written, in order.
	Links []domain.DeckThreadLink
	// Lines counts the system lines appended to threads.
	Lines int
}

// Policies returns the deck and thread policy reads of the fixture.
func (f *Fixture) Policies() contentports.DeckThreadPolicyRepository {
	return policies{f: f}
}

// ThreadScope returns the thread scope and participation reads of the fixture.
func (f *Fixture) ThreadScope() contentports.ThreadScopeRepository {
	return threads{f: f}
}

// Writes returns the attachment writes of the fixture.
func (f *Fixture) Writes() contentports.DeckThreadWriteRepository {
	return writes{f: f}
}

// Messages returns the system-line writes of the fixture.
func (f *Fixture) Messages() contentports.ThreadMessageRepository {
	return messages{f: f}
}

type policies struct {
	contentports.DeckThreadPolicyRepository
	f *Fixture
}

func (p policies) ResolveDeckID(context.Context, int64) (int64, error) {
	return p.f.DeckID, nil
}

func (p policies) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return p.f.DeckID, nil
}

func (p policies) GetThreadDeckPolicy(_ context.Context, threadID int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	pol, ok := p.f.Threads[threadID]
	if !ok {
		return domain.ThreadDeckPolicy{}, domain.ErrNotFound
	}
	return pol, nil
}

func (p policies) GetDeckPolicyInfo(context.Context, int64, time.Time) (contentports.DeckPolicyInfo, error) {
	return p.f.Deck, nil
}

type threads struct {
	contentports.ThreadScopeRepository
	f *Fixture
}

func (r threads) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	pol, ok := r.f.Threads[threadID]
	if !ok {
		return domain.ThreadSummary{}, domain.ErrNotFound
	}
	return domain.ThreadSummary{
		ID:          pol.ID,
		State:       pol.State,
		Scope:       pol.Scope,
		Access:      pol.Access,
		OwnerUserID: pol.OwnerUserID,
		TeamID:      pol.TeamID,
	}, nil
}

func (r threads) IsThreadParticipant(_ context.Context, threadID, agentID int64) (bool, error) {
	return r.f.Members[threadID][agentID], nil
}

func (r threads) IsAgentParticipantInAnyThread(_ context.Context, agentID int64, threadIDs []int64) (bool, error) {
	for _, id := range threadIDs {
		if r.f.Members[id][agentID] {
			return true, nil
		}
	}
	return false, nil
}

func (r threads) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r threads) HasSessionTeamThreadScope(context.Context, int64, int64, int64, *int64) (bool, error) {
	return false, nil
}

type writes struct {
	contentports.DeckThreadWriteRepository
	f *Fixture
}

func (w writes) AttachDeckToThread(_ context.Context, link domain.DeckThreadLink) (bool, error) {
	w.f.Links = append(w.f.Links, link)
	return true, nil
}

func (w writes) UpdateDeckAudience(context.Context, int64, string) (bool, error) {
	return true, nil
}

type messages struct {
	contentports.ThreadMessageRepository
	f *Fixture
}

func (m messages) AppendThreadSystemMessage(
	context.Context,
	domain.ThreadSummary,
	*int64,
	*int64,
	string,
	string,
	json.RawMessage,
	time.Time,
) (int64, error) {
	m.f.Lines++
	return int64(1000 + m.f.Lines), nil
}
