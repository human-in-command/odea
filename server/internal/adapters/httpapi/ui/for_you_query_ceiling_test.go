package ui

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type readCounts struct {
	itemThreads, sessionProjects, projectIndex, repoColors, threadContexts int
	sections, sessionCards, waitCards, consents, declaredModels            int
}

type countingForYouRepo struct {
	*stubForYouThreadsRepo
	uiports.UIProjectIndexRepository
	uiports.UIOverviewSessionsRepository
	reads      readCounts
	measuredAt time.Time
}

func (r *countingForYouRepo) ListForYouSections(context.Context, int64, time.Time, time.Time) (uiports.UIForYouSectionsData, error) {
	r.reads.sections++
	return uiports.UIForYouSectionsData{Extras: &uiports.UIForYouSectionExtras{}}, nil
}

func (r *countingForYouRepo) ListForYouSessionCards(context.Context, int64) (uiports.UIForYouSessionCardsData, error) {
	r.reads.sessionCards++
	contextMax := 100
	return uiports.UIForYouSessionCardsData{ContextSessions: []uiports.UIForYouContextSessionRow{{
		SessionID: 7, SessionCode: "abc", ContextUsed: 10,
		Measure: uiports.UIForYouSessionMeasure{ContextMax: &contextMax, MeasuredAt: &r.measuredAt, LastSeenAt: r.measuredAt},
	}}, Compactions: []uiports.UIForYouCompactionRow{{ActionID: 9, SessionID: 7}}, DeclaredModelsRead: true}, nil
}

func (r *countingForYouRepo) ListForYouItemThreads(context.Context, int64, []int64, []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	r.reads.itemThreads++
	return map[int64]int64{}, map[int64]int64{}, map[int64]string{}, nil
}

func (r *countingForYouRepo) ListSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	r.reads.sessionProjects++
	return nil, nil
}

func (r *countingForYouRepo) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	r.reads.projectIndex++
	return domain.NewProjectIndex(nil, nil, nil, nil), nil
}

func (r *countingForYouRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	r.reads.repoColors++
	return nil, nil
}

type countingActionsRepo struct {
	*stubForYouActionsRepo
	reads *readCounts
}

func (r countingActionsRepo) ListOpenPermissionWaitCards(context.Context, int64) ([]uiports.PermissionWaitCard, error) {
	r.reads.waitCards++
	return nil, nil
}

type countingConsentRepo struct {
	*stubForYouLaunchConsentRepo
	reads *readCounts
}

func (r countingConsentRepo) ListConsentAwaitingInstallations(context.Context, int64) ([]uiports.ConsentInstallationRow, error) {
	r.reads.consents++
	return nil, nil
}

type countingSessionReads struct{ reads *readCounts }

func (r countingSessionReads) ListInstallationsDeclaredModels(context.Context, []int64) []httpx.DeclaredModelsRow {
	r.reads.declaredModels++
	return nil
}

func (r countingSessionReads) ListActiveToolOutages(context.Context, []int64, time.Time) ([]domain.ToolOutage, error) {
	return nil, nil
}

func TestForYouReadsContextTablesNoMoreThanOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &countingForYouRepo{measuredAt: now, stubForYouThreadsRepo: &stubForYouThreadsRepo{
		openThreads: []uiports.UIForYouOpenThreadRow{{ID: 1, State: domain.ThreadStateOpen, LastActivity: now}},
	}}
	svc := uiapp.NewService(uiapp.Stores{
		Views:            &stubForYouViewsRepo{},
		ForYouSections:   repo,
		ForYouThreads:    repo,
		ProjectIndex:     repo,
		OverviewSessions: repo,
		Actions:          countingActionsRepo{&stubForYouActionsRepo{}, &repo.reads},
		LaunchConsent:    countingConsentRepo{&stubForYouLaunchConsentRepo{}, &repo.reads},
	}, clk, "test")
	handler := NewHandler(Deps{
		Clock:   clk,
		DBReady: true,
		Logger:  slog.Default(),
		UI:      svc,
		Reads: &httpx.ReadModel{
			Clock:    clk,
			UI:       &ovTestViews{},
			Sessions: countingSessionReads{reads: &repo.reads},
			LoadContexts: func(context.Context, int64, []int64) map[int64]httpx.ThreadContext {
				repo.reads.threadContexts++
				return map[int64]httpx.ThreadContext{}
			},
		},
	})

	rec := httptest.NewRecorder()
	handler.handleUIForYou(rec, operatorRequest("/api/v3/ui/for-you"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	ceiling := readCounts{itemThreads: 1, sessionProjects: 1, projectIndex: 1, threadContexts: 1, sections: 1, sessionCards: 1}
	if repo.reads != ceiling {
		t.Fatalf("For you reads = %+v, ceiling %+v", repo.reads, ceiling)
	}
}
