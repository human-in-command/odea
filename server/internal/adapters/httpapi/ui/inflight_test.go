package ui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

func waitForWaiters(t *testing.T, h *Handler, key inflightKey, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if h.inflight.waitersFor(key) >= want {
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("timed out waiting for %d waiters on key %+v (got %d)", want, key, h.inflight.waitersFor(key))
}

func waitForSignal(t *testing.T, ch <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func TestInflightCoalescingIdenticalCalls(t *testing.T) {
	h := NewHandler(Deps{})
	var calls atomic.Int32
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	fn := func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		n := calls.Add(1)
		if n == 1 {
			entered <- struct{}{}
			<-release
		}
		w.Header().Set("X-Test-Header", "alpha")
		httpx.WriteJSON(w, http.StatusOK, map[string]int64{"user": actor.UserID, "call": int64(n)})
	}

	req0 := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/for-you?a=1&b=2", nil), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	key := buildInflightKey(req0, domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "/api/v3/ui/for-you")

	const nWaiters = 6
	recs := make([]*httptest.ResponseRecorder, nWaiters)
	var wg sync.WaitGroup
	for i := range nWaiters {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			target := "/api/v3/ui/for-you?a=1&b=2"
			if idx%2 == 1 {
				target = "/api/v3/ui/for-you?b=2&a=1"
			}
			req := withActor(httptest.NewRequest(http.MethodGet, target, nil), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
			rec := httptest.NewRecorder()
			h.serveCoalesced(rec, req, "/api/v3/ui/for-you", fn)
			recs[idx] = rec
		}(i)
	}

	waitForSignal(t, entered, "leader entry")
	waitForWaiters(t, h, key, nWaiters)
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want 1", got)
	}
	wantBody := recs[0].Body.String()
	for i, rec := range recs {
		if rec.Code != http.StatusOK {
			t.Fatalf("caller %d status = %d, want 200", i, rec.Code)
		}
		if rec.Header().Get("X-Test-Header") != "alpha" {
			t.Fatalf("caller %d header = %q, want alpha", i, rec.Header().Get("X-Test-Header"))
		}
		if rec.Body.String() != wantBody {
			t.Fatalf("caller %d body = %q, want %q", i, rec.Body.String(), wantBody)
		}
		rec.Header().Set("X-Test-Header", fmt.Sprintf("mutated-%d", i))
	}

	recAfter := httptest.NewRecorder()
	h.serveCoalesced(recAfter, req0, "/api/v3/ui/for-you", fn)
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls after completion = %d, want 2", got)
	}
}

func TestInflightIsolation(t *testing.T) {
	type reqSpec struct {
		name  string
		route string
		url   string
		lang  string
		actor domain.Actor
	}
	baseActor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	cases := []struct {
		name string
		a, b reqSpec
	}{
		{
			name: "different users",
			a:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you", actor: baseActor},
			b:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you", actor: domain.Actor{Kind: domain.ActorOperator, UserID: 8}},
		},
		{
			name: "different platform admin flag",
			a:    reqSpec{route: "/api/v3/ui/activity", url: "/api/v3/ui/activity", actor: baseActor},
			b:    reqSpec{route: "/api/v3/ui/activity", url: "/api/v3/ui/activity", actor: domain.Actor{Kind: domain.ActorOperator, UserID: 7, PlatformAdmin: true}},
		},
		{
			name: "different queries",
			a:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you?context=work", actor: baseActor},
			b:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you?context=all", actor: baseActor},
		},
		{
			name: "different accept-language",
			a:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you", lang: "fr-FR", actor: baseActor},
			b:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you", lang: "en-US", actor: baseActor},
		},
		{
			name: "different routes",
			a:    reqSpec{route: "/api/v3/ui/for-you", url: "/api/v3/ui/for-you", actor: baseActor},
			b:    reqSpec{route: "/api/v3/ui/overview", url: "/api/v3/ui/overview", actor: baseActor},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(Deps{})
			var calls atomic.Int32
			bothEntered := make(chan struct{}, 2)
			release := make(chan struct{})
			fn := func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
				n := calls.Add(1)
				bothEntered <- struct{}{}
				<-release
				httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": actor.UserID, "seq": n, "lang": detectRequestLang(r)})
			}

			makeReq := func(s reqSpec) *http.Request {
				req := withActor(httptest.NewRequest(http.MethodGet, s.url, nil), s.actor)
				if s.lang != "" {
					req.Header.Set("Accept-Language", s.lang)
				}
				return req
			}

			var recA, recB *httptest.ResponseRecorder
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				recA = httptest.NewRecorder()
				h.serveCoalesced(recA, makeReq(tc.a), tc.a.route, fn)
			}()
			go func() {
				defer wg.Done()
				recB = httptest.NewRecorder()
				h.serveCoalesced(recB, makeReq(tc.b), tc.b.route, fn)
			}()

			waitForSignal(t, bothEntered, "first handler")
			waitForSignal(t, bothEntered, "second handler")
			close(release)
			wg.Wait()

			if got := calls.Load(); got != 2 {
				t.Fatalf("calls = %d, want 2 (must never coalesce %s)", got, tc.name)
			}
			if recA.Code != http.StatusOK || recB.Code != http.StatusOK {
				t.Fatalf("statuses = (%d, %d), want (200, 200)", recA.Code, recB.Code)
			}
			if recA.Body.String() == recB.Body.String() {
				t.Fatalf("responses unexpectedly identical for %s: %s", tc.name, recA.Body.String())
			}
		})
	}
}

func TestInflightCancellationSafety(t *testing.T) {
	h := NewHandler(Deps{})
	var calls atomic.Int32
	var flightCtxErr atomic.Value
	entered := make(chan struct{}, 1)
	release := make(chan struct{})

	fn := func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		calls.Add(1)
		entered <- struct{}{}
		<-release
		if err := r.Context().Err(); err != nil {
			flightCtxErr.Store(err.Error())
		} else {
			flightCtxErr.Store("")
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]int64{"ok": actor.UserID})
	}

	ctx1, cancel1 := context.WithCancel(context.Background())
	req1 := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/overview?window_h=3", nil).WithContext(ctx1), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	req2 := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/overview?window_h=3", nil), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	key := buildInflightKey(req1, domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "/api/v3/ui/overview")

	rec1 := httptest.NewRecorder()
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		h.serveCoalesced(rec1, req1, "/api/v3/ui/overview", fn)
	}()

	waitForSignal(t, entered, "leader entry")

	rec2 := httptest.NewRecorder()
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		h.serveCoalesced(rec2, req2, "/api/v3/ui/overview", fn)
	}()

	waitForWaiters(t, h, key, 2)
	cancel1()
	waitForSignal(t, done1, "caller 1 exit after cancel")

	if rec1.Code != httpx.StatusClientClosedRequest {
		t.Fatalf("caller 1 status = %d, want %d", rec1.Code, httpx.StatusClientClosedRequest)
	}

	close(release)
	waitForSignal(t, done2, "caller 2 completion")

	if got := calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want 1", got)
	}
	if rec2.Code != http.StatusOK {
		t.Fatalf("caller 2 status = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}
	if gotErr, _ := flightCtxErr.Load().(string); gotErr != "" {
		t.Fatalf("flight context saw error %q after caller 1 cancel", gotErr)
	}
}

func TestInflightUnauthenticatedNeverCoalesced(t *testing.T) {
	h := NewHandler(Deps{})
	var calls atomic.Int32
	fn := func(w http.ResponseWriter, _ *http.Request, _ domain.Actor) {
		calls.Add(1)
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}

	actors := []struct {
		name       string
		actor      domain.Actor
		wantStatus int
	}{
		{name: "anonymous", actor: domain.Actor{}, wantStatus: http.StatusUnauthorized},
		{name: "machine", actor: domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineName: "m"}, wantStatus: http.StatusForbidden},
	}

	for _, tc := range actors {
		for range 3 {
			req := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/for-you", nil), tc.actor)
			rec := httptest.NewRecorder()
			h.serveCoalesced(rec, req, "/api/v3/ui/for-you", fn)
			if rec.Code != tc.wantStatus {
				t.Fatalf("%s status = %d, want %d", tc.name, rec.Code, tc.wantStatus)
			}
		}
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("calls = %d, want 0", got)
	}
	if len(h.inflight.calls) != 0 {
		t.Fatalf("inflight map not empty: %d", len(h.inflight.calls))
	}
}

func TestInflightTimeoutAndPanicRecovery(t *testing.T) {
	h := NewHandler(Deps{})
	h.inflight.timeout = 25 * time.Millisecond

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	reqTimeout := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/recent", nil), actor)
	recTimeout := httptest.NewRecorder()
	h.serveCoalesced(recTimeout, reqTimeout, "/api/v3/ui/recent", func(w http.ResponseWriter, r *http.Request, _ domain.Actor) {
		<-r.Context().Done()
		httpx.WriteError(w, r, nil, r.Context().Err())
	})
	if recTimeout.Code != http.StatusGatewayTimeout {
		t.Fatalf("timeout status = %d, want 504: %s", recTimeout.Code, recTimeout.Body.String())
	}

	reqPanic := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/recent?p=1", nil), actor)
	recPanic := httptest.NewRecorder()
	h.serveCoalesced(recPanic, reqPanic, "/api/v3/ui/recent", func(http.ResponseWriter, *http.Request, domain.Actor) {
		panic("boom")
	})
	if recPanic.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500: %s", recPanic.Code, recPanic.Body.String())
	}
	if len(h.inflight.calls) != 0 {
		t.Fatalf("inflight map not empty after panic/timeout: %d", len(h.inflight.calls))
	}
}

type inflightGate struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func newInflightGate() *inflightGate {
	return &inflightGate{
		entered: make(chan struct{}, 8),
		release: make(chan struct{}),
	}
}

func (g *inflightGate) hit() {
	if g.calls.Add(1) == 1 {
		g.entered <- struct{}{}
		<-g.release
	}
}

type inflightViewsRepo struct {
	uiports.ViewsRepository
	gate *inflightGate
}

func (r *inflightViewsRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	r.gate.hit()
	return uiports.UIForYouData{}, nil
}

type inflightForYouHistoryRepo struct {
	uiports.UIForYouHistoryRepository
	gate *inflightGate
}

func (r *inflightForYouHistoryRepo) ListForYouHistoryKeys(context.Context, int64, int64, bool, int) ([]uiports.UIForYouHistoryKey, error) {
	r.gate.hit()
	return nil, nil
}

func (r *inflightForYouHistoryRepo) ListForYouHistoryEntries(context.Context, int64, bool, int, time.Time) ([]uiports.UIForYouHistoryEntryRow, error) {
	return nil, nil
}

type inflightOverviewViewsRepo struct {
	uiports.UIOverviewViewsRepository
	networkGate  *inflightGate
	activityGate *inflightGate
}

func (r *inflightOverviewViewsRepo) GetNetworkGraph(context.Context, int64, time.Time, time.Time) (uiports.UINetworkGraph, error) {
	r.networkGate.hit()
	return uiports.UINetworkGraph{}, nil
}

func (r *inflightOverviewViewsRepo) ListActivity(context.Context, int64, bool, uiports.UIActivityFilter) ([]uiports.UIActivityEntry, error) {
	r.activityGate.hit()
	return nil, nil
}

type inflightQuotasRepo struct {
	uiports.UIQuotasRepository
	quotasGate   *inflightGate
	historyGate  *inflightGate
	forecastGate *inflightGate
}

func (r *inflightQuotasRepo) ListUIQuotaAccounts(context.Context, int64) ([]uiports.UIQuotaAccountRow, error) {
	r.quotasGate.hit()
	return nil, nil
}

func (r *inflightQuotasRepo) ListUIQuotaWindows(context.Context, int64) ([]uiports.UIQuotaWindowRow, error) {
	return nil, nil
}

func (r *inflightQuotasRepo) ListUIQuotaHistory(context.Context, int64, time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	r.historyGate.hit()
	return nil, nil
}

func (r *inflightQuotasRepo) ListUIQuotaForecastSeries(context.Context, int64, time.Time, time.Duration) ([]uiports.UIQuotaSeriesRow, error) {
	r.forecastGate.hit()
	return nil, nil
}

type inflightRecentRepo struct {
	uiports.UIRecentRepository
	gate *inflightGate
}

func (r *inflightRecentRepo) GetLastVisibleMessageID(context.Context, int64) (int64, error) {
	r.gate.hit()
	return 0, nil
}

func (r *inflightRecentRepo) ListRecentMessages(context.Context, int64, *time.Time, *int64) ([]uiports.UIRecentMessageRow, error) {
	return nil, nil
}

func (r *inflightRecentRepo) ListRecentDeliveries(context.Context, int64, time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	return nil, nil
}

func (r *inflightRecentRepo) ListSilentSessionCandidates(context.Context, int64) ([]uiports.UISilentCandidateRow, error) {
	return nil, nil
}

type inflightDataMarksRepo struct {
	uiports.UIDataMarksRepository
}

func (r *inflightDataMarksRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]uiports.AccountMarks, error) {
	return nil, nil
}

type inflightPresenceRepo struct {
	uiports.UIPresenceActivityRepository
}

func (r *inflightPresenceRepo) ListOpenNonHumanSessionIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}

type inflightForYouSectionsRepo struct {
	uiports.UIForYouSectionsRepository
}

func (r *inflightForYouSectionsRepo) ListForYouSimpleSections(context.Context, int64) (uiports.UIForYouSimpleSections, error) {
	return uiports.UIForYouSimpleSections{}, nil
}

func (r *inflightForYouSectionsRepo) ListForYouJoinRequests(context.Context, int64, time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
	return nil, nil
}

func (r *inflightForYouSectionsRepo) ListForYouOpenPermissions(context.Context, int64, time.Time) ([]uiports.UIForYouPermissionRow, error) {
	return nil, nil
}

type inflightActionsRepo struct {
	uiports.UIActionsRepository
}

func (r *inflightActionsRepo) ListOpenPermissionWaitCards(context.Context, int64) ([]uiports.PermissionWaitCard, error) {
	return nil, nil
}

type inflightLaunchConsentRepo struct {
	uiports.LaunchConsentRepository
}

func (r *inflightLaunchConsentRepo) ListConsentAwaitingInstallations(context.Context, int64) ([]uiports.ConsentInstallationRow, error) {
	return nil, nil
}

func TestInflightAllNineRoutesCoalesced(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	fyGate := newInflightGate()
	fyHistGate := newInflightGate()
	ovGate := newInflightGate()
	netGate := newInflightGate()
	qGate := newInflightGate()
	qHistGate := newInflightGate()
	qFcGate := newInflightGate()
	recGate := newInflightGate()
	actGate := newInflightGate()

	sessRepo := &ovTestSessionsRepo{
		listSessionsHook: func() {
			ovGate.hit()
		},
	}

	fyThreads := &stubForYouThreadsRepo{}
	svc := uiapp.NewService(uiapp.Stores{
		Views:                 &inflightViewsRepo{gate: fyGate},
		ForYouSections:        &inflightForYouSectionsRepo{},
		ForYouThreads:         fyThreads,
		Actions:               &inflightActionsRepo{},
		LaunchConsent:         &inflightLaunchConsentRepo{},
		ForYouHistory:         &inflightForYouHistoryRepo{gate: fyHistGate},
		OverviewViews:         &inflightOverviewViewsRepo{networkGate: netGate, activityGate: actGate},
		Quotas:                &inflightQuotasRepo{quotasGate: qGate, historyGate: qHistGate, forecastGate: qFcGate},
		DataMarks:             &inflightDataMarksRepo{},
		Recent:                &inflightRecentRepo{gate: recGate},
		PresenceActivity:      &inflightPresenceRepo{},
		OverviewSessions:      sessRepo,
		OverviewWork:          &ovTestWorkRepo{},
		OverviewActors:        &ovTestActorsRepo{},
		OverviewThreads:       &ovTestThreadsRepo{},
		OverviewThreadMembers: &ovTestThreadMembersRepo{},
		OverviewSharing:       &ovTestSharingRepo{},
	}, clk, "test")

	mux := http.NewServeMux()
	h := Register(mux, Deps{
		Clock:   clk,
		DBReady: true,
		UI:      svc,
		Reads:   &httpx.ReadModel{Clock: clk, UI: &ovTestViews{}, Teams: &ovTestTeamContexts{}, PresenceTracker: httpx.NewUserPresenceTracker()},
	})

	routes := []struct {
		path string
		gate *inflightGate
	}{
		{"/api/v3/ui/for-you", fyGate},
		{"/api/v3/ui/for-you/history", fyHistGate},
		{"/api/v3/ui/overview", ovGate},
		{"/api/v3/ui/network", netGate},
		{"/api/v3/ui/quotas", qGate},
		{"/api/v3/ui/quotas/history", qHistGate},
		{"/api/v3/ui/quotas/forecast", qFcGate},
		{"/api/v3/ui/recent", recGate},
		{"/api/v3/ui/activity", actGate},
	}

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	for _, rt := range routes {
		t.Run(rt.path, func(t *testing.T) {
			const n = 3
			recs := make([]*httptest.ResponseRecorder, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					req := withActor(httptest.NewRequest(http.MethodGet, rt.path, nil), actor)
					rec := httptest.NewRecorder()
					mux.ServeHTTP(rec, req)
					recs[idx] = rec
				}(i)
			}

			waitForSignal(t, rt.gate.entered, rt.path+" gate")
			key := inflightKey{userID: actor.UserID, actorKind: actor.Kind, route: rt.path, lang: "en"}
			waitForWaiters(t, h, key, n)
			close(rt.gate.release)
			wg.Wait()

			if got := rt.gate.calls.Load(); got != 1 {
				t.Fatalf("%s repo calls = %d, want 1", rt.path, got)
			}
			wantBody := recs[0].Body.String()
			for i, rec := range recs {
				if rec.Code != http.StatusOK {
					t.Fatalf("%s caller %d status = %d, want 200: %s", rt.path, i, rec.Code, rec.Body.String())
				}
				if rec.Body.String() != wantBody {
					t.Fatalf("%s caller %d body mismatch", rt.path, i)
				}
			}
		})
	}
}
