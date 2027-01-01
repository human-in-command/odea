package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// viewsStub stands for the read model's UI source: every method answers the empty
// value, except UserSpaceExists, which accepts any space key of the tests below.
type viewsStub struct{}

func (viewsStub) ResolveTextRefs(context.Context, int64, httpx.TextRefTargets) ([]httpx.TextRefQueryRow, error) {
	return nil, nil
}
func (viewsStub) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return nil
}
func (viewsStub) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return nil
}
func (viewsStub) ListPersistedUserActivity(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (viewsStub) ListLastHumanMessages(context.Context, int64, []int64, int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (viewsStub) TeamContexts() ports.TeamContextRepository { return nil }
func (viewsStub) LoadOverviewSessionSpaces(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	return nil, nil
}
func (viewsStub) LoadOverviewSessionProjects(context.Context, int64, []int64) map[int64]domain.ProjectIndexRepo {
	return nil
}
func (viewsStub) LoadOverviewRequestedLevels(context.Context, []int64) map[int64]string { return nil }
func (viewsStub) UserSpaceExists(context.Context, int64, string) (bool, error)          { return true, nil }
func (viewsStub) RepoColors(context.Context, int64) map[string]httpx.RepoColor {
	return nil
}

type recentRepo struct{ uiports.UIRecentRepository }

func (r *recentRepo) ListSilentSessionCandidates(context.Context, int64) ([]uiports.UISilentCandidateRow, error) {
	return []uiports.UISilentCandidateRow{{ThreadID: 10, SessionID: 11, Code: "s1", Handle: "a@m"}}, nil
}
func (r *recentRepo) GetLastVisibleMessageID(context.Context, int64) (int64, error) { return 0, nil }
func (r *recentRepo) ListRecentMessages(context.Context, int64, *time.Time, *int64) ([]uiports.UIRecentMessageRow, error) {
	return []uiports.UIRecentMessageRow{{ID: 1, ThreadID: 10, CreatedAt: time.Now()}}, nil
}
func (r *recentRepo) ListRecentDeliveries(context.Context, int64, time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	return nil, nil
}

type presenceRepo struct {
	uiports.UIPresenceActivityRepository
}

func (r *presenceRepo) ListOpenNonHumanSessionIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (r *presenceRepo) ListPersistedUserActivity(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *presenceRepo) ListLastHumanMessages(context.Context, int64, []int64, int64) (map[int64]time.Time, error) {
	return nil, nil
}

type overviewSessionsRepo struct {
	uiports.UIOverviewSessionsRepository
}

func (r *overviewSessionsRepo) GetOverviewFirstMessageAt(context.Context, int64) (*time.Time, error) {
	return nil, nil
}
func (r *overviewSessionsRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]uiports.UIOverviewSeriesBucket, error) {
	return nil, nil
}
func (r *overviewSessionsRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return nil, nil
}
func (r *overviewSessionsRepo) ListOverviewSessions(context.Context, int64, time.Time, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionRow, error) {
	return nil, nil
}
func (r *overviewSessionsRepo) ListOverviewSessionThreadCounts(context.Context, int64, []int64, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	return nil, nil
}

type overviewActorsRepo struct {
	uiports.UIOverviewActorsRepository
}

func (r *overviewActorsRepo) ListOverviewHumans(context.Context, int64, time.Time, time.Time) ([]uiports.UIOverviewHumanRow, error) {
	return nil, nil
}
func (r *overviewActorsRepo) ListOverviewActiveGuests(context.Context, int64, time.Time, time.Time) ([]uiports.UIOverviewGuestRow, error) {
	return nil, nil
}

type overviewThreadMembersRepo struct {
	uiports.UIOverviewThreadMembersRepository
}

func (r *overviewThreadMembersRepo) LoadOverviewThreadMeta(context.Context, []int64) (uiports.UIOverviewThreadMeta, error) {
	return uiports.UIOverviewThreadMeta{}, nil
}

type overviewSharingRepo struct {
	uiports.UIOverviewSharingRepository
}

func (r *overviewSharingRepo) ListOverviewAvailabilities(context.Context, int64, time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	return nil, nil
}
func (r *overviewSharingRepo) ListOverviewUserTeams(context.Context, int64) ([]uiports.UIOverviewUserTeamRow, error) {
	return nil, nil
}
func (r *overviewSharingRepo) LoadOverviewTeamRoster(context.Context, []int64, []int64) (uiports.UIOverviewTeamRoster, error) {
	return uiports.UIOverviewTeamRoster{}, nil
}

type overviewThreadsRepo struct {
	uiports.UIOverviewThreadsRepository
}

func (r *overviewThreadsRepo) ListMessageHistory(_ context.Context, _ int64, since, until time.Time, _ int) ([]uiports.UIHistoryMessageRow, error) {
	return []uiports.UIHistoryMessageRow{{ID: 1, ThreadID: 10, CreatedAt: until}}, nil
}
func (r *overviewThreadsRepo) ListThreadSpans(_ context.Context, _ int64, since, until time.Time, _ int) ([]uiports.UIThreadSpanRow, error) {
	return []uiports.UIThreadSpanRow{{ThreadID: 10, OpenedAt: until}}, nil
}
func (r *overviewThreadsRepo) ListOverviewThreads(context.Context, int64, time.Time, bool) ([]uiports.UIOverviewThreadRow, error) {
	return []uiports.UIOverviewThreadRow{{ID: 10, Subject: "a thread"}}, nil
}
func (r *overviewThreadsRepo) ListOverviewThreadMessages(context.Context, []int64, time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	return nil, nil
}
func (r *overviewThreadsRepo) ListOverviewThreadLast3(context.Context, []int64) ([]uiports.UIOverviewLast3Row, error) {
	return nil, nil
}

type peopleRepo struct{ uiports.UIPeopleRepository }

func (r *peopleRepo) ListMyPeopleOrgs(context.Context, int64) ([]uiports.UIPeopleOrgSummary, error) {
	return []uiports.UIPeopleOrgSummary{{ID: 1}}, nil
}
func (r *peopleRepo) ListOrgTeams(context.Context, int64) ([]uiports.UIPeopleTeamRow, error) {
	return []uiports.UIPeopleTeamRow{{ID: 20, Name: "team"}}, nil
}
func (r *peopleRepo) ListOrgTeamMembers(context.Context, int64) ([]uiports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (r *peopleRepo) ListOrgMembers(context.Context, int64) ([]uiports.UIPeopleMemberRow, error) {
	return nil, nil
}

type peopleAdminRepo struct {
	uiports.UIPeopleAdminRepository
}

func (r *peopleAdminRepo) ListOrgInvitations(context.Context, int64) ([]uiports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (r *peopleAdminRepo) ListOrgFormerMembers(context.Context, int64) ([]uiports.UIPeopleFormerRow, error) {
	return nil, nil
}

type teamContextsRepo struct{ ports.TeamContextRepository }

func (r *teamContextsRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	return nil, nil
}

type viewsRepo struct{ uiports.ViewsRepository }

func (r *viewsRepo) GetUserProfile(context.Context, int64) (uiports.UIUserProfile, error) {
	return uiports.UIUserProfile{}, nil
}
func (r *viewsRepo) GetForYou(context.Context, int64, time.Time) (uiports.UIForYouData, error) {
	return uiports.UIForYouData{}, nil
}

func unreadContexts(ctx context.Context, userID int64, threadIDs []int64) map[int64]httpx.ThreadContext {
	out := make(map[int64]httpx.ThreadContext, len(threadIDs))
	for _, id := range threadIDs {
		out[id] = httpx.ThreadContext{
			Spaces: domain.SpaceSet{Unreadable: true},
			Unread: []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex},
		}
	}
	return out
}

func operatorRequest(target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	return withActor(r, domain.Actor{Kind: domain.ActorOperator, UserID: 7})
}

func wantProjectIndex(t *testing.T, parts []apiv3.UnreadPart) {
	t.Helper()
	if len(parts) != 1 || parts[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", parts)
	}
}

func TestUIResponsesNameAnUnreadProjectIndex(t *testing.T) {
	down := errors.New("db unavailable")
	clock := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	reads := func() *httpx.ReadModel {
		return &httpx.ReadModel{
			Clock:        clock,
			UI:           viewsStub{},
			LoadContexts: unreadContexts,
			LoadContextsWith: func(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex, idxErr error) map[int64]httpx.ThreadContext {
				return unreadContexts(ctx, userID, threadIDs)
			},
		}
	}

	t.Run("recent feed", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{Recent: &recentRepo{}, PresenceActivity: &presenceRepo{}}, clock, "test")
		h := NewHandler(Deps{Clock: clock, UI: svc, Reads: reads()})
		rec := httptest.NewRecorder()
		h.handleUIRecent(rec, operatorRequest("/api/v3/ui/recent?context=work&since_s=30"))
		var payload recentResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Items) != 0 {
			t.Fatalf("an unreadable thread stays in the recent feed: %+v", payload.Items)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("silent sessions", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{Recent: &recentRepo{}, PresenceActivity: &presenceRepo{}, ProjectIndex: &projectIndexUIRepo{err: down}}, clock, "test")
		h := NewHandler(Deps{Clock: clock, UI: svc, Reads: reads()})
		rec := httptest.NewRecorder()
		h.handleUISilentSessions(rec, operatorRequest("/api/v3/ui/threads/silent?context=work"))
		var payload silentSessionsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("message history", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{OverviewThreads: &overviewThreadsRepo{}}, clock, "test")
		h := NewHandler(Deps{Clock: clock, UI: svc, Reads: reads()})
		rec := httptest.NewRecorder()
		h.handleUIMessageHistory(rec, operatorRequest("/api/v3/ui/message-history?window_h=1&context=work"))
		var payload MessageHistoryResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Messages) != 0 {
			t.Fatalf("an unreadable thread stays in the history: %+v", payload.Messages)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("teams screen", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{
			Views:          &viewsRepo{},
			People:         &peopleRepo{},
			PeopleAdmin:    &peopleAdminRepo{},
			TeamContexts:   &teamContextsRepo{},
			TeamVisibility: &teamVisibilityRepo{avails: []uiports.UITeamAvailabilityRef{{TeamID: 20, Repo: "repo-a", MachineID: 3}}},
			ProjectIndex:   &projectIndexUIRepo{err: down},
		}, clock, "test")
		h := NewHandler(Deps{Clock: clock, UI: svc, Reads: reads()})
		rec := httptest.NewRecorder()
		h.handleUIPeople(rec, operatorRequest("/api/v3/ui/people?context=work"))
		var payload struct {
			Unread []apiv3.UnreadPart `json:"unread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("for you repository approvals", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{Views: &viewsRepo{}, ProjectIndex: &projectIndexUIRepo{err: down}}, clock, "test")
		h := NewHandler(Deps{
			Clock: clock, UI: svc, Reads: reads(), HasProjects: false,
			LoadForYouUnapprovedRepositories: func(context.Context, int64) ([]httpx.ForYouUnapprovedRepoJSON, []apiv3.UnreadPart) {
				return []httpx.ForYouUnapprovedRepoJSON{{Key: "repo-a"}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
			},
		})
		rec := httptest.NewRecorder()
		h.handleUIForYou(rec, operatorRequest("/api/v3/ui/for-you?context=work"))
		var payload ForYouPayloadJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("for you structure requests", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{Views: &viewsRepo{}}, clock, "test")
		h := NewHandler(Deps{
			Clock: clock, UI: svc, Reads: reads(), HasProjects: false,
			LoadForYouStructureRequests: func(context.Context, int64) ([]httpx.ForYouStructureRequestJSON, []apiv3.UnreadPart) {
				return []httpx.ForYouStructureRequestJSON{{ID: 3}}, []apiv3.UnreadPart{apiv3.UnreadPartStructureRequests}
			},
		})
		rec := httptest.NewRecorder()
		h.handleUIForYou(rec, operatorRequest("/api/v3/ui/for-you?context=work"))
		body := rec.Body.String()
		if !strings.Contains(body, `"unread":["structure_requests"]`) || !strings.Contains(body, `"structure_requests":[{"id":3`) || !strings.Contains(body, `"badge":1`) {
			t.Errorf("for you = %s", body)
		}
	})

	t.Run("overview (Network view)", func(t *testing.T) {
		svc := uiapp.NewService(uiapp.Stores{
			OverviewSessions:      &overviewSessionsRepo{},
			OverviewActors:        &overviewActorsRepo{},
			OverviewThreads:       &overviewThreadsRepo{},
			OverviewThreadMembers: &overviewThreadMembersRepo{},
			OverviewSharing:       &overviewSharingRepo{},
			TeamVisibility:        &teamVisibilityRepo{},
			ProjectIndex:          &projectIndexUIRepo{err: down},
		}, clock, "test")
		h := NewHandler(Deps{Clock: clock, DBReady: true, UI: svc, Reads: reads()})
		rec := httptest.NewRecorder()
		h.handleUIOverview(rec, operatorRequest("/api/v3/ui/overview?window_h=3&context=work"))
		var payload struct {
			Window struct {
				Threads []map[string]any `json:"threads"`
			} `json:"window"`
			Unread []apiv3.UnreadPart `json:"unread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Window.Threads) != 0 {
			t.Fatalf("an unreadable thread stays in the overview: %+v", payload.Window.Threads)
		}
		wantProjectIndex(t, payload.Unread)
	})
}
