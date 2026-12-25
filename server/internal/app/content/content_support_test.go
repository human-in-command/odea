package content

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type contentSupportStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.SupportRepository
	contentports.DeckReadRepository
	contentports.DeckThreadLinkRepository
	ownerUserID   *int64
	wakeupTeamID  *int64
	wakeupErr     error
	endpoints     []contentports.ThreadParticipantEndpoint
	deckThreads   []domain.DeckThreadLink
	feedbackAt    time.Time
	feedbackFound bool
	modifiedIDs   []int64
}

func (r *contentSupportStubRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, Subject: "Test"}, nil
}

func (r *contentSupportStubRepo) IsUserThreadMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *contentSupportStubRepo) GetThreadOwnerUserID(_ context.Context, _ int64) (*int64, error) {
	return r.ownerUserID, nil
}

func (r *contentSupportStubRepo) GetThreadWakeupOwnerAndTeam(_ context.Context, _ int64) (*int64, *int64, error) {
	if r.wakeupErr != nil {
		return nil, nil, r.wakeupErr
	}
	return r.ownerUserID, r.wakeupTeamID, nil
}

func (r *contentSupportStubRepo) ListThreadParticipantEndpoints(_ context.Context, _ int64) ([]contentports.ThreadParticipantEndpoint, error) {
	return r.endpoints, nil
}

func (r *contentSupportStubRepo) GetDeck(_ context.Context, _, deckID int64, _ bool) (domain.Deck, error) {
	return domain.Deck{ID: deckID, ThreadID: 10}, nil
}

func (r *contentSupportStubRepo) GetDeckThreadLink(_ context.Context, deckID, threadID int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{DeckID: deckID, ThreadID: threadID, IsOrigin: true}, nil
}

func (r *contentSupportStubRepo) ListDeckThreads(_ context.Context, _ int64) ([]domain.DeckThreadLink, error) {
	return r.deckThreads, nil
}

func (r *contentSupportStubRepo) ListDeckFeedbackSends(_ context.Context, _ int64, _ []int64) ([]domain.DeckSend, error) {
	if !r.feedbackFound {
		return nil, nil
	}
	return []domain.DeckSend{{At: r.feedbackAt}}, nil
}

func (r *contentSupportStubRepo) ListDeckBlocksModifiedAfter(_ context.Context, _ int64, _ time.Time) ([]int64, error) {
	return r.modifiedIDs, nil
}

func newSupportTestService(repo *contentSupportStubRepo) *Service {
	return NewService(nil, Stores{
		Threads:         repo,
		Support:         repo,
		Decks:           repo,
		DeckThreadLinks: repo,
	}, nil, nil, domain.SecretKeyRing{})
}

func TestCollectThreadWakeupChannelsDeduplicates(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	team := int64(8)
	repo := &contentSupportStubRepo{
		ownerUserID:  &owner,
		wakeupTeamID: &team,
		endpoints: []contentports.ThreadParticipantEndpoint{
			{MachineID: 11, UserID: 3},
			{MachineID: 11, UserID: 9},
			{MachineID: 12, UserID: 0},
		},
	}
	svc := newSupportTestService(repo)

	got := svc.CollectThreadWakeupChannels(context.Background(), 42)
	want := []string{"thread_42", "user_3", "team_8", "machine_11", "user_9", "machine_12"}
	if !slices.Equal(got, want) {
		t.Fatalf("CollectThreadWakeupChannels = %v, want %v", got, want)
	}

	repoNoTeam := &contentSupportStubRepo{
		ownerUserID:  &owner,
		wakeupTeamID: nil,
		endpoints:    []contentports.ThreadParticipantEndpoint{{MachineID: 11, UserID: 3}},
	}
	svcNoTeam := newSupportTestService(repoNoTeam)
	gotNoTeam := svcNoTeam.CollectThreadWakeupChannels(context.Background(), 42)
	wantNoTeam := []string{"thread_42", "user_3", "machine_11"}
	if !slices.Equal(gotNoTeam, wantNoTeam) {
		t.Fatalf("CollectThreadWakeupChannels (participants-only) = %v, want %v", gotNoTeam, wantNoTeam)
	}
}

func TestLookupDeckFeedbackAndThreadOwner(t *testing.T) {
	t.Parallel()
	owner := int64(5)
	feedbackAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &contentSupportStubRepo{
		ownerUserID: &owner,
		deckThreads: []domain.DeckThreadLink{
			{DeckID: 9, ThreadID: 10, IsOrigin: true},
			{DeckID: 9, ThreadID: 20},
		},
		feedbackAt:    feedbackAt,
		feedbackFound: true,
		modifiedIDs:   []int64{101, 102},
	}
	svc := newSupportTestService(repo)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if got := svc.GetThreadOwnerUserID(context.Background(), 42); got == nil || *got != 5 {
		t.Fatalf("GetThreadOwnerUserID = %v, want 5", got)
	}
	if got := svc.LookupDeckFeedback(context.Background(), op, 10, 9, string(domain.DeckNatureRead)); got != nil {
		t.Fatalf("expected nil for read deck, got %+v", got)
	}
	got := svc.LookupDeckFeedback(context.Background(), op, 10, 9, string(domain.DeckNatureDecide))
	if got == nil || !got.At.Equal(feedbackAt) || !slices.Equal(got.New, []int64{101, 102}) {
		t.Fatalf("unexpected LookupDeckFeedback: %+v", got)
	}
}
