package ui

import (
	"context"
	"slices"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// ListForYouSections returns the bounded per-user non-thread sections, join requests,
// and open permission requests of For You in a single repository call.
func (s *Service) ListForYouSections(ctx context.Context, userID int64, joinSince, now time.Time) (uiports.UIForYouSectionsData, error) {
	sections, err := s.stores.ForYouSections.ListForYouSections(ctx, userID, joinSince, now)
	if err != nil {
		return uiports.UIForYouSectionsData{}, err
	}
	sections.JoinRequests = slices.DeleteFunc(sections.JoinRequests, func(row uiports.UIForYouJoinRequestRow) bool {
		relation := domain.VisibleThreadRelation(row.ThreadScope, row.TeamVisibility, row.ThreadOwnerUserID == userID, row.ViewerIsTeamMember)
		return !domain.CanPerformThreadAction(domain.ThreadActionManageParticipants, relation)
	})
	return sections, nil
}

// ListForYouItemThreads returns the origin threads of actions and sessions, and the
// subjects of those the viewer can read, for the context of For You cards.
func (s *Service) ListForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	return s.stores.ForYouSections.ListForYouItemThreads(ctx, userID, actionIDs, sessionIDs)
}

// ListForYouSessionCards returns open compaction actions and active context-measured
// sessions for userID in a single repository call.
func (s *Service) ListForYouSessionCards(ctx context.Context, userID int64) (uiports.UIForYouSessionCardsData, error) {
	return s.stores.ForYouThreads.ListForYouSessionCards(ctx, userID)
}

// ListForYouOpenThreadCards returns open threads together with their next wakeups,
// latest visible messages, and recent excerpts in a single repository call.
func (s *Service) ListForYouOpenThreadCards(ctx context.Context, userID int64) (uiports.UIForYouOpenThreadCardsData, error) {
	return s.stores.ForYouThreads.ListForYouOpenThreadCards(ctx, userID)
}

func (s *Service) ForYouLaunchConsentCards(ctx context.Context, ownerUserID int64, read uiports.UIForYouConsentData) ([]apiv3.LaunchConsentCard, error) {
	reader := *s
	reader.stores.LaunchConsent = readConsentStore{LaunchConsentRepository: s.stores.LaunchConsent, read: read}
	reader.stores.Launch = readChoicesStore{UILaunchRepository: s.stores.Launch, read: read}
	return reader.LaunchConsentCards(ctx, ownerUserID)
}

type readConsentStore struct {
	uiports.LaunchConsentRepository
	read uiports.UIForYouConsentData
}

func (r readConsentStore) ListConsentAwaitingInstallations(context.Context, int64) ([]uiports.ConsentInstallationRow, error) {
	return r.read.Installations, nil
}

func (r readConsentStore) ListLastConsentActions(context.Context, []int64) ([]uiports.ConsentActionRow, error) {
	return r.read.Actions, nil
}

type readChoicesStore struct {
	uiports.UILaunchRepository
	read uiports.UIForYouConsentData
}

func (r readChoicesStore) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return r.read.Choices, nil
}
