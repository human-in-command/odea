package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type readRecorder struct{ reads []string }

func (r *readRecorder) read(name string) { r.reads = append(r.reads, name) }

func (r *readRecorder) assertCeiling(t *testing.T, ceiling []string) {
	t.Helper()
	left := slices.Clone(ceiling)
	for _, name := range r.reads {
		index := slices.Index(left, name)
		if index < 0 {
			t.Errorf("read %q is above the ceiling of the route; reads = %q", name, r.reads)
			continue
		}
		left = slices.Delete(left, index, index+1)
	}
}

type recordedOverviewRepo struct {
	uiports.UIOverviewSessionsRepository
	uiports.UIOverviewWorkRepository
	uiports.UIOverviewActorsRepository
	uiports.UIOverviewThreadsRepository
	uiports.UIOverviewThreadMembersRepository
	uiports.UIOverviewSharingRepository
	uiports.UIThreadContextRepository
	uiports.UIProjectIndexRepository
	ports.TeamContextRepository
	recorder *readRecorder
	now      time.Time
}

func (r *recordedOverviewRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]uiports.UIOverviewSeriesBucket, error) {
	r.recorder.read("window series")
	return nil, nil
}

func (r *recordedOverviewRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	r.recorder.read("repo colors")
	return nil, nil
}

func (r *recordedOverviewRepo) LoadOverviewSessionsBundle(context.Context, uiports.UIOverviewSessionsBundleRequest) (uiports.UIOverviewSessionsBundle, error) {
	r.recorder.read("sessions bundle")
	return uiports.UIOverviewSessionsBundle{
		Loaded:   true,
		Sessions: []uiports.UIOverviewSessionRow{{ID: 1, AgentID: 2, OwnerUserID: 7, Code: "mine", LastSeenAt: r.now}},
	}, nil
}

func (r *recordedOverviewRepo) ListOverviewHumans(context.Context, int64) ([]uiports.UIOverviewHumanRow, error) {
	r.recorder.read("humans")
	return []uiports.UIOverviewHumanRow{{AgentID: 3, Handle: "h", LastSeen: r.now}}, nil
}

func (r *recordedOverviewRepo) ListOverviewHumanThreadCounts(context.Context, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	r.recorder.read("human thread counts")
	return []uiports.UIOverviewAgentThreadCountRow{{AgentID: 3, ThreadID: 100, Count: 1}}, nil
}

func (r *recordedOverviewRepo) ListHumanThreadParticipations(context.Context, []int64) ([]uiports.UIHumanThreadParticipation, error) {
	r.recorder.read("human participations")
	return nil, nil
}

func (r *recordedOverviewRepo) ListOverviewActiveGuests(context.Context, int64) ([]uiports.UIOverviewGuestRow, error) {
	r.recorder.read("guests")
	return []uiports.UIOverviewGuestRow{{AgentID: 50, ThreadID: 100, AgentLastSeenAt: r.now}}, nil
}

func (r *recordedOverviewRepo) ListOverviewGuestVolumes(context.Context, []int64, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	r.recorder.read("guest volumes")
	return nil, nil
}

func (r *recordedOverviewRepo) ListOverviewThreads(context.Context, int64, time.Time, bool) ([]uiports.UIOverviewThreadRow, error) {
	r.recorder.read("threads")
	team := int64(20)
	return []uiports.UIOverviewThreadRow{{
		ID: 100, State: domain.ThreadStateOpen, Scope: "team", TeamID: &team,
		TeamContextTags: []string{"thread-tag"}, LastActivityAt: r.now,
	}}, nil
}

func (r *recordedOverviewRepo) ListOverviewThreadMessages(context.Context, []int64, time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	r.recorder.read("thread messages")
	return nil, nil
}

func (r *recordedOverviewRepo) ListOverviewThreadLast3(context.Context, []int64) ([]uiports.UIOverviewLast3Row, error) {
	r.recorder.read("thread last3")
	return nil, nil
}

func (r *recordedOverviewRepo) LoadOverviewThreadMeta(context.Context, []int64) (uiports.UIOverviewThreadMeta, error) {
	r.recorder.read("thread meta")
	return uiports.UIOverviewThreadMeta{}, nil
}

func (r *recordedOverviewRepo) ListOverviewAvailabilities(context.Context, int64, time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	r.recorder.read("availabilities")
	return []uiports.UIOverviewAvailabilityRow{{
		ID: 1, AgentID: 2, OwnerUserID: 7, TeamID: 10, OrgID: 1, TeamContextTags: []string{"availability-tag"},
	}}, nil
}

func (r *recordedOverviewRepo) ListOverviewUserTeams(context.Context, int64) ([]uiports.UIOverviewUserTeamRow, error) {
	r.recorder.read("user teams")
	return []uiports.UIOverviewUserTeamRow{{ID: 30, OrgID: 1, TeamContextTags: []string{"member-tag"}}}, nil
}

func (r *recordedOverviewRepo) ListOverviewTeamMembers(context.Context, []int64) ([]uiports.UIOverviewTeamMemberRow, error) {
	r.recorder.read("team members")
	return []uiports.UIOverviewTeamMemberRow{{TeamID: 30, UserID: 8}}, nil
}

func (r *recordedOverviewRepo) ListOverviewOrgCounts(context.Context, []int64) ([]uiports.UIOverviewOrgCountRow, error) {
	r.recorder.read("organization counts")
	return nil, nil
}

func (r *recordedOverviewRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	r.recorder.read("team context tags")
	return nil, nil
}

func (r *recordedOverviewRepo) LoadThreadContextInputs(context.Context, []int64, int64) uiports.ThreadContextInputs {
	r.recorder.read("thread context inputs")
	return uiports.ThreadContextInputs{}
}

func (r *recordedOverviewRepo) ListOverviewSessionExtras(context.Context, []int64) ([]uiports.OverviewSessionExtraRow, error) {
	r.recorder.read("session extras (request cache)")
	return nil, nil
}

func (r *recordedOverviewRepo) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	r.recorder.read("project index (request cache)")
	return domain.NewProjectIndex(nil, nil, nil, nil), nil
}

type recordedViews struct {
	viewsStub
	recorder *readRecorder
	service  *uiapp.Service
}

func (v *recordedViews) ListPersistedUserActivity(context.Context, []int64) (map[int64]time.Time, error) {
	v.recorder.read("persisted user activity")
	return nil, nil
}

func (v *recordedViews) ListLastHumanMessages(context.Context, int64, []int64, int64) (map[int64]time.Time, error) {
	v.recorder.read("last human messages")
	return nil, nil
}

func (v *recordedViews) LoadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	return v.service.LoadOverviewSessionSpaces(ctx, userID, sessionIDs)
}

func TestOverviewRepositoryReadsStayUnderTheirCeiling(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clock := ports.NewFakeClock(now)
	recorder := &readRecorder{}
	repo := &recordedOverviewRepo{recorder: recorder, now: now}
	service := uiapp.NewService(uiapp.Stores{
		OverviewSessions: repo, OverviewWork: repo, OverviewActors: repo, OverviewThreads: repo,
		OverviewThreadMembers: repo, OverviewSharing: repo, ThreadContext: repo, ProjectIndex: repo,
	}, clock, "test")
	handler := NewHandler(Deps{
		Clock:   clock,
		UI:      service,
		DBReady: true,
		ListSessionShades: func(context.Context, int64, []string) (map[string]int, error) {
			recorder.read("session shades")
			return nil, nil
		},
		Reads: &httpx.ReadModel{
			Clock:           clock,
			UI:              &recordedViews{recorder: recorder, service: service},
			Teams:           repo,
			PresenceTracker: httpx.NewUserPresenceTracker(),
			LoadContexts: func(ctx context.Context, userID int64, threadIDs []int64) map[int64]httpx.ThreadContext {
				return ThreadContextsFromApp(service.LoadThreadContexts(ctx, userID, threadIDs))
			},
		},
	})

	answer := httptest.NewRecorder()
	handler.handleUIOverview(answer, operatorRequest("/api/v3/ui/overview?window_h=3"))
	if answer.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", answer.Code, answer.Body.String())
	}
	var payload OverviewResponse
	if err := json.Unmarshal(answer.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	tags := make(map[int64][]string)
	for _, team := range payload.Teams {
		tags[team.ID] = team.ContextTags
	}
	if !slices.Equal(tags[10], []string{"availability-tag"}) || !slices.Equal(tags[30], []string{"member-tag"}) {
		t.Fatalf("team context tags = %v", tags)
	}
	recorder.assertCeiling(t, []string{
		"availabilities", "window series", "repo colors", "sessions bundle", "threads", "thread meta",
		"thread messages", "thread last3", "humans", "human thread counts", "human participations",
		"guests", "guest volumes", "user teams", "team members", "persisted user activity",
		"last human messages", "organization counts", "thread context inputs", "session shades",
		"project index (request cache)", "project index (request cache)", "session extras (request cache)",
	})
}

type recordedQuotasRepo struct {
	uiports.UIQuotasRepository
	uiports.UIDataMarksRepository
	recorder *readRecorder
}

func (r *recordedQuotasRepo) ListUIQuotaAccounts(context.Context, int64) ([]uiports.UIQuotaAccountRow, error) {
	r.recorder.read("accounts")
	r.recorder.read("allowances")
	return []uiports.UIQuotaAccountRow{{
		ID: 1, Provider: "anthropic", Type: domain.ToolAccountTypeSubscription,
		Marks: uiports.AccountMarks{Supervised: true},
	}}, nil
}

func (r *recordedQuotasRepo) ListUIQuotaWindows(context.Context, int64) ([]uiports.UIQuotaWindowRow, error) {
	r.recorder.read("windows")
	return nil, nil
}

func (r *recordedQuotasRepo) ListUIQuotaSlots(context.Context, int64) ([]domain.InstallationAccount, error) {
	r.recorder.read("slots")
	return nil, nil
}

func (r *recordedQuotasRepo) LoadAccountMarks(context.Context, int64) (map[int64]uiports.AccountMarks, error) {
	r.recorder.read("account marks")
	return nil, nil
}

func TestQuotasRepositoryReadsStayUnderTheirCeiling(t *testing.T) {
	clock := ports.NewFakeClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	recorder := &readRecorder{}
	repo := &recordedQuotasRepo{recorder: recorder}
	handler := NewHandler(Deps{
		Clock: clock,
		UI:    uiapp.NewService(uiapp.Stores{Quotas: repo, DataMarks: repo}, clock, "test"),
		GetOwnerAccountUsageSummary: func(context.Context, int64, time.Time) httpx.OwnerAccountUsageSummary {
			recorder.read("account usage")
			return httpx.OwnerAccountUsageSummary{}
		},
		OpenSessionsByAccount: func(context.Context, int64) (map[int64]int, error) {
			recorder.read("open sessions")
			return nil, nil
		},
	})

	answer := httptest.NewRecorder()
	handler.handleUIQuotas(answer, operatorRequest("/api/v3/ui/quotas"))
	if answer.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", answer.Code, answer.Body.String())
	}
	var payload quotasResponse
	if err := json.Unmarshal(answer.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.ToolAccounts) != 1 || !payload.ToolAccounts[0].Supervised {
		t.Fatalf("accounts = %s", answer.Body.String())
	}
	recorder.assertCeiling(t, []string{
		"accounts", "allowances", "windows", "slots", "account usage", "open sessions",
	})
}
