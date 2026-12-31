package session

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	sessionapp "odea/server/internal/app/session"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type pr2aStubUsageRepo struct {
	sessionports.SessionUsageRepository
	sessionports.SessionUsageBatchRepository
	queriedOwners   []int64
	sessions        []sessionports.UsageSessionRow
	samples         map[int64][]domain.UsageMinuteSample
	costMinutes     map[int64][]domain.UsageCostMinute
	quotaHistory    []domain.QuotaHistorySample
	usageAccounts   []sessionports.UsageAccountRow
	repoColors      map[string]int
	spawnActions    []sessionports.SessionSpawnActionRow
	threads         map[int64]string
	lineage         sessionports.SessionLineageData
	minuteDetail    sessionports.SessionMinuteDetail
	lineageCalls    int
	msgCountsCalls  int
	bundleCacheOpts []bool
}

func (r *pr2aStubUsageRepo) ListOwnerRepoColors(_ context.Context, ownerUserID int64) (map[string]int, error) {
	r.queriedOwners = append(r.queriedOwners, ownerUserID)
	return r.repoColors, nil
}

func (r *pr2aStubUsageRepo) ListUsageSessions(_ context.Context, ownerUserID int64, _, _ time.Time) ([]sessionports.UsageSessionRow, error) {
	r.queriedOwners = append(r.queriedOwners, ownerUserID)
	return r.sessions, nil
}

func (r *pr2aStubUsageRepo) ListSessionSpawnActions(context.Context, []int64) ([]sessionports.SessionSpawnActionRow, error) {
	return r.spawnActions, nil
}

func (r *pr2aStubUsageRepo) ListThreadSubjectsByIDs(context.Context, []int64) (map[int64]string, error) {
	return r.threads, nil
}

func (r *pr2aStubUsageRepo) GetOldestActivityMinute(context.Context) (*time.Time, error) {
	return nil, nil
}

func (r *pr2aStubUsageRepo) ListUsageMinuteSamples(context.Context, []int64, time.Time, time.Time, float64, int64) (map[int64][]domain.UsageMinuteSample, error) {
	return r.samples, nil
}

func (r *pr2aStubUsageRepo) ListUsageCacheMinutes(context.Context, []int64, time.Time, time.Time) (map[int64][]domain.UsageCacheMinute, error) {
	return nil, nil
}

func (r *pr2aStubUsageRepo) ListSessionMessageCounts(context.Context, []int64, time.Time, time.Time) (map[int64]sessionports.SessionMessageCounts, error) {
	r.msgCountsCalls++
	return nil, nil
}

func (r *pr2aStubUsageRepo) ListOwnerAccountCycleVolumes(context.Context, int64, []sessionports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	return nil, nil
}

func (r *pr2aStubUsageRepo) ListOwnerQuotaHistoryInRange(context.Context, int64, time.Time, time.Time) ([]domain.QuotaHistorySample, error) {
	return r.quotaHistory, nil
}

func (r *pr2aStubUsageRepo) ListOwnerAccountUsageSummary(context.Context, int64, time.Time) (sessionports.OwnerAccountUsageSummary, error) {
	return sessionports.OwnerAccountUsageSummary{}, nil
}

func (r *pr2aStubUsageRepo) ListOwnerHandoffUsage(context.Context, int64, time.Time, time.Time) ([]sessionports.HandoffUsageRow, error) {
	return nil, nil
}

func (r *pr2aStubUsageRepo) GetSessionMinuteDetail(context.Context, int64, int64, time.Time, time.Time) (sessionports.SessionMinuteDetail, error) {
	return r.minuteDetail, nil
}

func (r *pr2aStubUsageRepo) ListOwnerLaunchChains(context.Context, int64, []int64) (sessionports.LaunchChains, error) {
	return sessionports.LaunchChains{}, nil
}

func (r *pr2aStubUsageRepo) ListSessionLineage(context.Context, int64, []int64) (sessionports.SessionLineageData, error) {
	r.lineageCalls++
	return r.lineage, nil
}

func (r *pr2aStubUsageRepo) ListOwnerUsageAccounts(context.Context, int64, time.Time) ([]sessionports.UsageAccountRow, error) {
	return nil, nil
}

func (r *pr2aStubUsageRepo) LoadUsageWindowBundle(_ context.Context, ownerUserID int64, _, _ time.Time, _ float64, _ int64, includeCacheMinutes bool) (sessionports.UsageWindowBundle, error) {
	r.queriedOwners = append(r.queriedOwners, ownerUserID)
	r.bundleCacheOpts = append(r.bundleCacheOpts, includeCacheMinutes)
	return sessionports.UsageWindowBundle{
		Sessions:    r.sessions,
		Samples:     r.samples,
		CostMinutes: r.costMinutes,
	}, nil
}

func (r *pr2aStubUsageRepo) LoadOwnerUsageAccountsAndSummary(context.Context, int64, time.Time) (sessionports.OwnerUsageAccountsAndSummary, error) {
	return sessionports.OwnerUsageAccountsAndSummary{
		Accounts: r.usageAccounts,
		Summary: sessionports.OwnerAccountUsageSummary{
			ByAccount:  make(map[int64]sessionports.AccountUsageSummary),
			ByProvider: make(map[string]sessionports.AccountUsageSummary),
		},
	}, nil
}

func newUsageTestRouter(repo *pr2aStubUsageRepo, now time.Time, spaces map[int64]domain.SpaceSet) *Handler {
	clk := ports.NewFakeClock(now)
	return NewHandler(Deps{
		Clock:    clk,
		Reads:    &httpx.ReadModel{Clock: clk},
		Sessions: sessionapp.NewService(nil, sessionapp.Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test"),
		ResolveSessionSpacesForUsage: func(context.Context, int64, []int64) map[int64]domain.SpaceSet {
			return spaces
		},
	})
}

func callRouterHandler(t *testing.T, fn http.HandlerFunc, actor domain.Actor, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if actor.Kind != "" {
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func TestUsageEndpointAccessControlAndSpaceIsolation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	accPaid := int64(5)
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 101, Code: "w1", Role: "Dev Work", Agent: "a1", AgentType: "claude",
				Machine: "box", Repo: "work-repo", ToolAccountID: &accPaid,
				AccountProvider: "anthropic", AccountLabel: "Claude",
				BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour),
				InTok: 100, OutTok: 40, CRTok: 500, CWTok: 200, CacheWriteReported: true,
				Requests: 3, RequestsReported: true,
			},
			{
				ID: 102, Code: "p1", Role: "Dev Personal", Agent: "a2", AgentType: "gemini",
				Machine: "box", Repo: "personal-repo", ToolAccountID: &accPaid,
				AccountProvider: "google", AccountLabel: "Google",
				BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour),
				InTok: 900, OutTok: 300, CRTok: 4000, CacheWriteReported: false,
				RequestsReported: false,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			101: {{Bar: 45, Input: 100, Output: 40, CacheRead: 500, CacheWrite: 200, CacheWriteReported: true, Requests: 3, RequestsReported: true}},
			102: {{Bar: 45, Input: 900, Output: 300, CacheRead: 4000, CacheWriteReported: false, RequestsReported: false}},
		},
	}
	spaces := map[int64]domain.SpaceSet{
		101: {Keys: []string{"work"}},
		102: {Keys: []string{"personal"}},
		999: {Keys: []string{"work"}}, // caller agent session in "work"
	}
	rt := newUsageTestRouter(repo, now, spaces)

	// 1. Anonymous caller rejected with 401.
	if rec := callRouterHandler(t, rt.handleUsage, domain.Actor{Kind: domain.ActorAnonymous}, "/api/v3/usage"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /api/v3/usage = %d, want 401", rec.Code)
	}

	// 2. Machine token without X-Odea-Session rejected with 403.
	machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 1, MachineName: "box"}
	if rec := callRouterHandler(t, rt.handleUsage, machineActor, "/api/v3/usage"); rec.Code != http.StatusForbidden {
		t.Fatalf("machine GET /api/v3/usage = %d, want 403", rec.Code)
	}

	// 3. Agent session rejected on /api/v3/ui/usage with 403.
	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 999, AgentID: 3}
	if rec := callRouterHandler(t, rt.handleUIUsageParity, sessActor, "/api/v3/ui/usage"); rec.Code != http.StatusForbidden {
		t.Fatalf("session GET /api/v3/ui/usage = %d, want 403", rec.Code)
	}

	// 4. Agent session in "work" calling /api/v3/usage (with context=all or context=personal)
	// strictly queries ownerUserID=7 and never sees "personal" session 102.
	for _, target := range []string{"/api/v3/usage?window=24h", "/api/v3/usage?window=24h&context=all", "/api/v3/usage?window=24h&context=personal"} {
		repo.queriedOwners = nil
		rec := callRouterHandler(t, rt.handleUsage, sessActor, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body.String())
		}
		for _, uid := range repo.queriedOwners {
			if uid != 7 {
				t.Fatalf("queried foreign owner %d, want strictly 7", uid)
			}
		}
		var out apiv3.UsageResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", target, err)
		}
		if strings.Contains(target, "context=personal") {
			if len(out.Sessions) != 0 {
				t.Fatalf("work-scoped agent with context=personal saw %d sessions, want 0", len(out.Sessions))
			}
			continue
		}
		if len(out.Sessions) != 1 || out.Sessions[0].ID != 101 {
			t.Fatalf("work-scoped agent on %s saw %+v, want only session 101", target, out.Sessions)
		}
	}

	// 4b. Handoffs and subscriptions are owner-wide and not bounded to spaces: an agent never gets them.
	agentBody := callRouterHandler(t, rt.handleUsage, sessActor, "/api/v3/usage?window=24h").Body.String()
	for _, owned := range []string{`"handoffs":{`, `"subscriptions":{`} {
		if strings.Contains(agentBody, owned) {
			t.Fatalf("agent session response must not carry %s: %s", owned, agentBody)
		}
	}
	if !strings.Contains(agentBody, `"handoffs_succeeded":null`) {
		t.Fatalf("agent headline handoff counts must be null, not 0: %s", agentBody)
	}

	// 5. Owner operator with context=work sees the exact same single session 101 as the work agent.
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "owner"}
	opRec := callRouterHandler(t, rt.handleUsage, opActor, "/api/v3/usage?window=24h&context=work")
	if opRec.Code != http.StatusOK {
		t.Fatalf("operator GET /api/v3/usage?context=work = %d: %s", opRec.Code, opRec.Body.String())
	}
	var opOut apiv3.UsageResponse
	_ = json.Unmarshal(opRec.Body.Bytes(), &opOut)
	if len(opOut.Sessions) != 1 || opOut.Sessions[0].ID != 101 {
		t.Fatalf("operator ?context=work saw %+v, want session 101", opOut.Sessions)
	}
}

func TestUsageRoutesParityFiltersSliceAndQueryValidation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	// until = 12:01 -> 24h since = previous day 12:01, step = 30m, 48 bars.
	until := now.Truncate(time.Minute).Add(time.Minute)
	since := until.Add(-24 * time.Hour)
	sliceFrom := since.Add(40 * 30 * time.Minute).UTC().Format(time.RFC3339)
	sliceTo := since.Add(42 * 30 * time.Minute).UTC().Format(time.RFC3339)

	accPaid := int64(1)
	accFree := int64(2)
	tid := int64(42)
	repo := &pr2aStubUsageRepo{
		repoColors: map[string]int{"repo-a": 3},
		threads:    map[int64]string{42: "Usage thread"},
		spawnActions: []sessionports.SessionSpawnActionRow{
			{ResultRaw: []byte(`{"session_id":11}`), RequesterHandle: "coord@box", OriginThreadID: &tid, ParametersRaw: []byte(`{"level":"advanced"}`)},
		},
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 11, Code: "c11", Role: "Dev 11", Agent: "a11", AgentType: "claude",
				Machine: "box", Repo: "repo-a", ToolAccountID: &accPaid,
				AccountProvider: "anthropic", AccountLabel: "Claude",
				BillingTier: domain.BillingTierPaid, StartedAt: since.Add(time.Hour),
				InTok: 300, OutTok: 90, CRTok: 2000, CWTok: 600, CacheWriteReported: true,
				Requests: 6, RequestsReported: true,
			},
			{
				ID: 12, Code: "c12", Role: "Dev 12", Agent: "a12", AgentType: "gemini",
				Machine: "box", Repo: "repo-a", ToolAccountID: &accFree,
				AccountProvider: "google", AccountLabel: "GeminiFree",
				BillingTier: domain.BillingTierFree, StartedAt: since.Add(time.Hour),
				InTok: 500, OutTok: 100, CRTok: 1500, CacheWriteReported: false,
				RequestsReported: false,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			11: {
				{Bar: 10, Input: 100, Output: 30, CacheRead: 500, CacheWrite: 200, CacheWriteReported: true, Requests: 2, RequestsReported: true},
				{Bar: 40, Input: 200, Output: 60, CacheRead: 1500, CacheWrite: 400, CacheWriteReported: true, Requests: 4, RequestsReported: true},
			},
			12: {
				{Bar: 41, Input: 500, Output: 100, CacheRead: 1500, CacheWriteReported: false, RequestsReported: false},
			},
		},
	}

	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

	// Validation errors -> 422.
	for _, bad := range []string{
		"/api/v3/usage?billing_tier=tier",
		"/api/v3/usage?group_by=tier",
		"/api/v3/usage?metric=tokens",
		"/api/v3/usage?level=ultra",
		"/api/v3/usage?tool_account_id=0",
		"/api/v3/usage?slice_from=" + sliceFrom,
		"/api/v3/usage?slice_from=" + sliceTo + "&slice_to=" + sliceFrom,
		"/api/v3/usage?window=1h&slice_from=" + since.UTC().Format(time.RFC3339) + "&slice_to=" + since.Add(time.Hour).UTC().Format(time.RFC3339),
	} {
		if rec := callRouterHandler(t, rt.handleUsage, op, bad); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("GET %s = %d, want 422: %s", bad, rec.Code, rec.Body.String())
		}
	}

	// Parity between GET /api/v3/usage and GET /api/v3/ui/usage on sliced, grouped query.
	q := "?window=24h&slice_from=" + sliceFrom + "&slice_to=" + sliceTo + "&metric=input&group_by=billing_tier"
	recAPI := callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage"+q)
	recUI := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage"+q)
	if recAPI.Code != http.StatusOK || recUI.Code != http.StatusOK {
		t.Fatalf("status API=%d UI=%d", recAPI.Code, recUI.Code)
	}

	// Blocks without a source yet stay omitted: nothing empty is served in their place.
	apiBody := recAPI.Body.String()
	for _, omitted := range []string{`"context_cost"`, `"lineage"`, `"lineage_count"`} {
		if strings.Contains(apiBody, omitted) {
			t.Fatalf("expected %s omitted from /api/v3/usage response: %s", omitted, apiBody)
		}
	}
	for _, present := range []string{`"headline"`, `"subscriptions"`, `"handoffs"`} {
		if !strings.Contains(apiBody, present) {
			t.Fatalf("expected %s in /api/v3/usage response: %s", present, apiBody)
		}
	}

	var apiOut apiv3.UsageResponse
	if err := json.Unmarshal(recAPI.Body.Bytes(), &apiOut); err != nil {
		t.Fatalf("unmarshal /api/v3/usage: %v", err)
	}
	var uiOut uiUsageResponse
	if err := json.Unmarshal(recUI.Body.Bytes(), &uiOut); err != nil {
		t.Fatalf("unmarshal /api/v3/ui/usage: %v", err)
	}

	if uiOut.Filter == nil || !reflect.DeepEqual(*uiOut.Filter, apiOut.Filter) {
		t.Fatalf("filter mismatch UI=%+v API=%+v", uiOut.Filter, apiOut.Filter)
	}
	if uiOut.Rhythm == nil || !reflect.DeepEqual(*uiOut.Rhythm, apiOut.Rhythm) {
		t.Fatalf("rhythm mismatch UI=%+v API=%+v", uiOut.Rhythm, apiOut.Rhythm)
	}
	if uiOut.Compare == nil || !reflect.DeepEqual(*uiOut.Compare, apiOut.Compare) {
		t.Fatalf("compare mismatch UI=%+v API=%+v", uiOut.Compare, apiOut.Compare)
	}
	if len(uiOut.Sessions) != len(apiOut.Sessions) || len(apiOut.Sessions) != 2 {
		t.Fatalf("sessions len UI=%d API=%d, want 2", len(uiOut.Sessions), len(apiOut.Sessions))
	}
	for i := range apiOut.Sessions {
		if uiOut.Sessions[i].Measures == nil || !reflect.DeepEqual(*uiOut.Sessions[i].Measures, apiOut.Sessions[i].Measures) {
			t.Fatalf("session[%d] measures mismatch UI=%+v API=%+v", i, uiOut.Sessions[i].Measures, apiOut.Sessions[i].Measures)
		}
	}

	// Verify slice totals: input = 200 + 500 = 700; cache_write = 400 (partial); calls = 4 (partial).
	if apiOut.Compare.Total.Input == nil || *apiOut.Compare.Total.Input != 700 {
		t.Fatalf("Compare.Total.Input = %v, want 700", apiOut.Compare.Total.Input)
	}
	if apiOut.Compare.Total.CacheWrite == nil || *apiOut.Compare.Total.CacheWrite != 400 || !apiOut.Compare.Total.CacheWritePartial {
		t.Fatalf("Compare.Total.CacheWrite = (%v, %v), want (400, true)", apiOut.Compare.Total.CacheWrite, apiOut.Compare.Total.CacheWritePartial)
	}
	if apiOut.Compare.Total.Calls == nil || *apiOut.Compare.Total.Calls != 4 || !apiOut.Compare.Total.CallsPartial {
		t.Fatalf("Compare.Total.Calls = (%v, %v), want (4, true)", apiOut.Compare.Total.Calls, apiOut.Compare.Total.CallsPartial)
	}
}

func TestUsageAgentWithUnknownCallerSpacesFailsClosed(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	acc := int64(5)
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{{
			ID: 101, Code: "w1", Role: "Dev", Agent: "a1", AgentType: "claude",
			Machine: "box", Repo: "r", ToolAccountID: &acc, AccountProvider: "anthropic",
			BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour), InTok: 10,
		}},
		samples: map[int64][]domain.UsageMinuteSample{},
	}
	// The caller session 999 is absent from the resolved space map (lookup failed or unknown).
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{101: {Keys: []string{"work"}}})
	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 999, AgentID: 3}
	rec := callRouterHandler(t, rt.handleUsage, sessActor, "/api/v3/usage?window=24h&context=all")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var out apiv3.UsageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sessions) != 0 {
		t.Fatalf("agent with unknown spaces saw %d sessions, want 0", len(out.Sessions))
	}

	// Caller with AllSpaces sees the work session.
	rt = newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{101: {Keys: []string{"work"}}, 999: {AllSpaces: true}})
	rec = callRouterHandler(t, rt.handleUsage, sessActor, "/api/v3/usage?window=24h&context=all")
	out = apiv3.UsageResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sessions) != 1 {
		t.Fatalf("AllSpaces agent saw %d sessions, want 1", len(out.Sessions))
	}
}

func TestUIUsageMeasuresMatchedBySessionIDWithFilteredRow(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	paid, free := int64(1), int64(2)
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{ID: 21, Code: "a", Role: "A", Agent: "a", AgentType: "claude", Machine: "box", Repo: "r", ToolAccountID: &free,
				AccountProvider: "google", BillingTier: domain.BillingTierFree, StartedAt: now.Add(-time.Hour), InTok: 111},
			{ID: 22, Code: "b", Role: "B", Agent: "b", AgentType: "claude", Machine: "box", Repo: "r", ToolAccountID: &paid,
				AccountProvider: "anthropic", BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour), InTok: 222},
		},
		samples: map[int64][]domain.UsageMinuteSample{},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	q := "?window=24h&billing_tier=paid"
	var apiOut apiv3.UsageResponse
	var uiOut uiUsageResponse
	if err := json.Unmarshal(callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage"+q).Body.Bytes(), &apiOut); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage"+q).Body.Bytes(), &uiOut); err != nil {
		t.Fatal(err)
	}
	want := map[int64]apiv3.UsageMeasureTotals{}
	for _, s := range apiOut.Sessions {
		want[s.ID] = s.Measures
	}
	for _, s := range uiOut.Sessions {
		if s.Measures == nil {
			continue
		}
		w, ok := want[s.ID]
		if !ok || !reflect.DeepEqual(*s.Measures, w) {
			t.Fatalf("session %d measures %+v do not match API %+v", s.ID, s.Measures, w)
		}
	}
}

func TestUsageEndpointReturnsErrorWhenSnapshotUnavailable(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	rt := NewHandler(Deps{Clock: ports.NewFakeClock(now), Reads: &httpx.ReadModel{}})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	rec := callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage?window=24h")
	if rec.Code < http.StatusInternalServerError {
		t.Fatalf("unavailable snapshot = %d, want a 5xx error rather than an empty screen: %s", rec.Code, rec.Body.String())
	}
}

func TestUsageLineageServedToOwnerNotToAgentSession(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	acc := int64(5)
	row := func(id int64) sessionports.UsageSessionRow {
		return sessionports.UsageSessionRow{
			ID: id, Code: "c", Role: "Dev", Agent: "a", AgentType: "claude", Machine: "box", Repo: "r",
			ToolAccountID: &acc, AccountProvider: "anthropic", BillingTier: domain.BillingTierPaid,
			StartedAt: now.Add(-time.Hour), InTok: 10,
		}
	}
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{row(11), row(12)},
		samples:  map[int64][]domain.UsageMinuteSample{},
		lineage: sessionports.SessionLineageData{
			Edges: []sessionports.HandoffLineageEdge{{PredecessorID: 11, SuccessorID: 12, TriggerKind: "auto", RequestedAt: now.Add(-30 * time.Minute), DoneAt: now.Add(-29 * time.Minute)}},
			Sessions: []sessionports.LineageSessionRow{
				{ID: 11, Code: "c11", Tool: "claude", StartedAt: now.Add(-time.Hour)},
				{ID: 12, Code: "c12", Tool: "claude", StartedAt: now.Add(-30 * time.Minute)},
			},
		},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{999: {AllSpaces: true}, 11: {AllSpaces: true}, 12: {AllSpaces: true}})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	var out apiv3.UsageResponse
	rec := callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage?window=24h")
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(out.Sessions))
	}
	for _, s := range out.Sessions {
		if len(s.Lineage) != 2 || s.LineageCount == nil || *s.LineageCount != 2 || s.Lineage[0].SessionID != 11 {
			t.Fatalf("session %d lineage = %+v (%v), want the chain 11 then 12", s.ID, s.Lineage, s.LineageCount)
		}
	}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 999, AgentID: 3}
	if body := callRouterHandler(t, rt.handleUsage, agent, "/api/v3/usage?window=24h").Body.String(); strings.Contains(body, `"lineage"`) {
		t.Fatalf("an agent session must not get lineage: %s", body)
	}
}

func callMinutes(t *testing.T, rt *Handler, actor domain.Actor, id, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v3/usage/sessions/"+id+"/minutes"+query, nil)
	req.SetPathValue("id", id)
	if actor.Kind != "" {
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	}
	rec := httptest.NewRecorder()
	rt.handleUsageSessionMinutes(rec, req)
	return rec
}

func TestUsageSessionMinutesAccessAndShape(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	minute := now.Add(-10 * time.Minute).Truncate(time.Minute)
	in, calls := int64(100), int64(2)
	repo := &pr2aStubUsageRepo{minuteDetail: sessionports.SessionMinuteDetail{
		Found:   true,
		Session: sessionports.LineageSessionRow{ID: 101, Code: "w1", Role: "Dev", Tool: "claude", StartedAt: now.Add(-time.Hour)},
		Minutes: []sessionports.SessionMinuteRow{{Minute: minute, WorkingSeconds: 30, Input: in, Output: 5, CacheRead: 900, Requests: &calls}},
	}}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{
		101: {Keys: []string{"work"}},
		998: {Keys: []string{"personal"}}, // caller agent pinned to personal
		999: {Keys: []string{"work"}},     // caller agent pinned to work
	})

	if rec := callMinutes(t, rt, domain.Actor{Kind: domain.ActorAnonymous}, "101", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d, want 401", rec.Code)
	}
	if rec := callMinutes(t, rt, domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 1}, "101", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("machine token without session = %d, want 403", rec.Code)
	}
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	rec := callMinutes(t, rt, op, "101", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("operator = %d: %s", rec.Code, rec.Body.String())
	}
	var out apiv3.UsageSessionMinutesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.SessionID != 101 || len(out.Minutes) != 1 || out.Minutes[0].Measures.Calls == nil || *out.Minutes[0].Measures.Calls != 2 {
		t.Fatalf("response = %+v, want one minute with 2 calls", out)
	}
	if out.Totals.Input == nil || *out.Totals.Input != 100 || out.Lineage == nil {
		t.Fatalf("totals/lineage = %+v / %v, want input 100 and an empty (non-null) lineage", out.Totals, out.Lineage)
	}

	same := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 999, AgentID: 3}
	sameRec := callMinutes(t, rt, same, "101", "")
	if sameRec.Code != http.StatusOK {
		t.Fatalf("agent in the same space = %d, want 200", sameRec.Code)
	}
	var agentOut apiv3.UsageSessionMinutesResponse
	if err := json.Unmarshal(sameRec.Body.Bytes(), &agentOut); err != nil {
		t.Fatal(err)
	}
	if agentOut.Lineage != nil || !strings.Contains(sameRec.Body.String(), `"lineage":null`) {
		t.Fatalf("an agent must get lineage null (unknown), got %s", sameRec.Body.String())
	}
	if rec := callMinutes(t, rt, domain.Actor{Kind: domain.ActorGateway, UserID: 7}, "101", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("gateway = %d, want 403", rec.Code)
	}
	other := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 998, AgentID: 4}
	if rec := callMinutes(t, rt, other, "101", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("agent pinned to another space = %d, want 404 (not revealed)", rec.Code)
	}
	unknown := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 555, AgentID: 5}
	if rec := callMinutes(t, rt, unknown, "101", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("agent with unknown spaces = %d, want 404 (fail closed)", rec.Code)
	}
	for _, bad := range []string{"?from=nope", "?from=2026-12-20T00:00:00Z&to=2026-12-20T11:00:00Z", "?from=2026-12-20T10:00:00Z&to=2026-12-20T09:00:00Z"} {
		if rec := callMinutes(t, rt, op, "101", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("GET %s = %d, want 422", bad, rec.Code)
		}
	}
	if rec := callMinutes(t, rt, op, "abc", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad id = %d, want 422", rec.Code)
	}
	missing := &pr2aStubUsageRepo{}
	if rec := callMinutes(t, newUsageTestRouter(missing, now, nil), op, "404", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session = %d, want 404", rec.Code)
	}
}

func TestUsageSessionMinutesHidesOutOfContextLineageAndTargets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	hidden := int64(103)
	repo := &pr2aStubUsageRepo{
		minuteDetail: sessionports.SessionMinuteDetail{
			Found:   true,
			Session: sessionports.LineageSessionRow{ID: 102, Code: "w2", Tool: "claude", StartedAt: now.Add(-time.Hour)},
			Events: []sessionports.SessionHandoffEventRow{
				{HandoffID: 1, Kind: "handoff_out", At: now.Add(-20 * time.Minute), TargetSessionID: &hidden},
			},
		},
		lineage: sessionports.SessionLineageData{
			Edges: []sessionports.HandoffLineageEdge{
				{PredecessorID: 101, SuccessorID: 102, TriggerKind: "auto", RequestedAt: now.Add(-50 * time.Minute), DoneAt: now.Add(-49 * time.Minute)},
				{PredecessorID: 102, SuccessorID: 103, TriggerKind: "manual", RequestedAt: now.Add(-20 * time.Minute), DoneAt: now.Add(-19 * time.Minute)},
			},
			Sessions: []sessionports.LineageSessionRow{
				{ID: 101, Code: "w1", Tool: "claude", StartedAt: now.Add(-2 * time.Hour)},
				{ID: 102, Code: "w2", Tool: "claude", StartedAt: now.Add(-time.Hour)},
				{ID: 103, Code: "p3", Tool: "claude", StartedAt: now.Add(-20 * time.Minute)},
			},
		},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{
		101: {Keys: []string{"work"}}, 102: {Keys: []string{"work"}}, 103: {Keys: []string{"personal"}},
	})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	rec := callMinutes(t, rt, op, "102", "?context=work")
	if rec.Code != http.StatusOK {
		t.Fatalf("operator = %d: %s", rec.Code, rec.Body.String())
	}
	var out apiv3.UsageSessionMinutesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lineage) != 2 || out.Lineage[0].SessionID != 101 || out.Lineage[1].SessionID != 102 {
		t.Fatalf("lineage = %+v, want only the work steps 101 then 102", out.Lineage)
	}
	if last := out.Lineage[1]; last.HandoffCause != nil || last.HandoffDurationS != nil {
		t.Fatalf("the last visible step must not keep the handoff to a hidden step: %+v", last)
	}
	body := rec.Body.String()
	if strings.Contains(body, "103") || strings.Contains(body, "p3") {
		t.Fatalf("the out-of-context session leaked: %s", body)
	}
	if !strings.Contains(callMinutes(t, rt, op, "102", "?context=all").Body.String(), `"target_session_id":103`) {
		t.Fatalf("with every context the target must stay visible")
	}

	// Only one visible step left: same as a chain of one, an empty list for an operator.
	rec = callMinutes(t, rt, op, "103", "?context=personal")
	if rec.Code != http.StatusOK {
		t.Fatalf("operator personal = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"lineage":[]`) {
		t.Fatalf("a single visible step must give an empty lineage: %s", rec.Body.String())
	}
}

func TestUIUsageIncludeSubscriptionsParam(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	accPaid := int64(5)
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 101, Code: "w1", Role: "Dev", Agent: "a1", AgentType: "claude",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid,
				AccountProvider: "anthropic", AccountLabel: "Claude",
				BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour),
				InTok: 100, OutTok: 40, CRTok: 500, CacheWriteReported: true,
				Requests: 3, RequestsReported: true,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			101: {{Bar: 45, Input: 100, Output: 40, CacheRead: 500, CacheWrite: 200, CacheWriteReported: true, Requests: 3, RequestsReported: true}},
		},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{101: {Keys: []string{"work"}}})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	recDefault := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage?window=24h")
	if recDefault.Code != http.StatusOK {
		t.Fatalf("default GET /api/v3/ui/usage = %d: %s", recDefault.Code, recDefault.Body.String())
	}
	var outDefault uiUsageResponse
	if err := json.Unmarshal(recDefault.Body.Bytes(), &outDefault); err != nil {
		t.Fatalf("unmarshal default: %v", err)
	}
	if outDefault.Subscriptions == nil {
		t.Fatalf("expected subscriptions when include_subscriptions is omitted")
	}

	recSkip := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage?window=24h&include_subscriptions=false")
	if recSkip.Code != http.StatusOK {
		t.Fatalf("skip GET /api/v3/ui/usage = %d: %s", recSkip.Code, recSkip.Body.String())
	}
	var outSkip uiUsageResponse
	if err := json.Unmarshal(recSkip.Body.Bytes(), &outSkip); err != nil {
		t.Fatalf("unmarshal skip: %v", err)
	}
	if outSkip.Subscriptions != nil {
		t.Fatalf("expected nil subscriptions when include_subscriptions=false, got %+v", outSkip.Subscriptions)
	}
	if len(outSkip.Sessions) != 1 || outSkip.Rhythm == nil || outSkip.Compare == nil {
		t.Fatalf("expected sessions, rhythm, and compare to still be populated")
	}

	recBad := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage?include_subscriptions=maybe")
	if recBad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid include_subscriptions = %d, want 422", recBad.Code)
	}
}

func TestUIUsageFilterOptionsAndRedundantReadCuts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	accPaid, accFree := int64(5), int64(8)
	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 101, Code: "w1", Role: "Dev", Agent: "a1", AgentType: "claude",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid,
				AccountProvider: "anthropic", AccountLabel: "Claude",
				BillingTier: domain.BillingTierPaid, StartedAt: now.Add(-time.Hour),
				InTok: 100, OutTok: 40, CRTok: 500, Requests: 3, RequestsReported: true,
			},
			{
				ID: 102, Code: "g1", Role: "Reviewer", Agent: "a2", AgentType: "gemini",
				Machine: "box", Repo: "web-app", ToolAccountID: &accFree,
				AccountProvider: "google", AccountLabel: "GeminiPool",
				BillingTier: domain.BillingTierFree, StartedAt: now.Add(-time.Hour),
				InTok: 200, OutTok: 50, CRTok: 600, Requests: 4, RequestsReported: true,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			101: {{Bar: 45, Input: 100, Output: 40, CacheRead: 500, Requests: 3, RequestsReported: true}},
			102: {{Bar: 46, Input: 200, Output: 50, CacheRead: 600, Requests: 4, RequestsReported: true}},
		},
		lineage: sessionports.SessionLineageData{
			Edges: []sessionports.HandoffLineageEdge{{
				PredecessorID: 101, SuccessorID: 102, TriggerKind: "auto",
				RequestedAt: now.Add(-30 * time.Minute), DoneAt: now.Add(-29 * time.Minute),
			}},
			Sessions: []sessionports.LineageSessionRow{
				{ID: 101, Code: "w1", Tool: "claude", StartedAt: now.Add(-time.Hour)},
				{ID: 102, Code: "g1", Tool: "gemini", StartedAt: now.Add(-30 * time.Minute)},
			},
		},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{
		101: {AllSpaces: true},
		102: {AllSpaces: true},
	})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	// GET /api/v3/ui/usage with active facet filters must keep full pre-facet
	// filter_options, skip lineage & message counts, and still request cache minutes.
	recUI := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage?window=24h&billing_tier=paid&tool=claude&project=odea")
	if recUI.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/ui/usage = %d: %s", recUI.Code, recUI.Body.String())
	}
	if repo.lineageCalls != 0 {
		t.Fatalf("expected 0 ListSessionLineage calls on /api/v3/ui/usage, got %d", repo.lineageCalls)
	}
	if repo.msgCountsCalls != 0 {
		t.Fatalf("expected 0 ListSessionMessageCounts calls on /api/v3/ui/usage, got %d", repo.msgCountsCalls)
	}
	if len(repo.bundleCacheOpts) != 1 || !repo.bundleCacheOpts[0] {
		t.Fatalf("expected LoadUsageWindowBundle(includeCacheMinutes=true) on /api/v3/ui/usage, got %v", repo.bundleCacheOpts)
	}

	var uiOut uiUsageResponse
	if err := json.Unmarshal(recUI.Body.Bytes(), &uiOut); err != nil {
		t.Fatalf("unmarshal /api/v3/ui/usage: %v", err)
	}
	if len(uiOut.Sessions) != 1 || uiOut.Sessions[0].ID != 101 {
		t.Fatalf("expected only session 101 after facet filters, got %+v", uiOut.Sessions)
	}
	if uiOut.FilterOptions == nil {
		t.Fatal("expected filter_options in /api/v3/ui/usage response")
	}
	if len(uiOut.FilterOptions.Accounts) != 2 ||
		uiOut.FilterOptions.Accounts[0] != (apiv3.UsageFilterAccountOption{ID: 5, Label: "Claude"}) ||
		uiOut.FilterOptions.Accounts[1] != (apiv3.UsageFilterAccountOption{ID: 8, Label: "GeminiPool"}) {
		t.Fatalf("unexpected filter_options.accounts: %+v", uiOut.FilterOptions.Accounts)
	}
	if !reflect.DeepEqual(uiOut.FilterOptions.Projects, []string{"odea", "web-app"}) {
		t.Fatalf("unexpected filter_options.projects: %+v", uiOut.FilterOptions.Projects)
	}
	if !reflect.DeepEqual(uiOut.FilterOptions.Tools, []string{"claude", "gemini"}) {
		t.Fatalf("unexpected filter_options.tools: %+v", uiOut.FilterOptions.Tools)
	}

	// GET /api/v3/usage keeps lineage intact, skips message counts & cache minutes,
	// and does not emit filter_options on the frozen public contract.
	repo.bundleCacheOpts = nil
	recAPI := callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage?window=24h")
	if recAPI.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/usage = %d: %s", recAPI.Code, recAPI.Body.String())
	}
	if repo.lineageCalls != 1 {
		t.Fatalf("expected 1 ListSessionLineage call on /api/v3/usage, got %d", repo.lineageCalls)
	}
	if repo.msgCountsCalls != 0 {
		t.Fatalf("expected 0 ListSessionMessageCounts calls on /api/v3/usage, got %d", repo.msgCountsCalls)
	}
	if len(repo.bundleCacheOpts) != 1 || repo.bundleCacheOpts[0] {
		t.Fatalf("expected LoadUsageWindowBundle(includeCacheMinutes=false) on /api/v3/usage, got %v", repo.bundleCacheOpts)
	}
	if strings.Contains(recAPI.Body.String(), `"filter_options"`) {
		t.Fatalf("frozen public GET /api/v3/usage must not emit filter_options: %s", recAPI.Body.String())
	}
	var apiOut apiv3.UsageResponse
	if err := json.Unmarshal(recAPI.Body.Bytes(), &apiOut); err != nil {
		t.Fatalf("unmarshal /api/v3/usage: %v", err)
	}
	if len(apiOut.Sessions) != 2 || len(apiOut.Sessions[0].Lineage) != 2 {
		t.Fatalf("expected intact lineage on /api/v3/usage, got %+v", apiOut.Sessions)
	}
}

func TestUsageEndpointsEstimatedCostUSDParity(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	until := now.Truncate(time.Minute).Add(time.Minute)
	since := until.Add(-24 * time.Hour)
	sliceFrom := since.Add(40 * 30 * time.Minute).UTC().Format(time.RFC3339)
	sliceTo := since.Add(42 * 30 * time.Minute).UTC().Format(time.RFC3339)

	opus := "claude-opus-5-5"
	unknown := "unpriced-model-x"
	accPaid := int64(1)
	accFree := int64(2)
	accLocal := int64(3)

	repo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 1, Code: "c1", Role: "Paid", Agent: "a1", AgentType: "", Adapter: "claude-code",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid, AccountProvider: "anthropic",
				BillingTier: domain.BillingTierPaid, Model: &opus, StartedAt: since,
				InTok: 1_000_000, OutTok: 500_000, CRTok: 2_000_000, CWTok: 1_000_000, CacheWriteReported: true,
				Requests: 5, RequestsReported: true,
			},
			{
				ID: 2, Code: "c2", Role: "Free", Agent: "a2", AgentType: "gemini",
				Machine: "box", Repo: "odea", ToolAccountID: &accFree, AccountProvider: "google",
				BillingTier: domain.BillingTierFree, Model: &unknown, StartedAt: since,
				InTok: 200_000, Requests: 2, RequestsReported: true,
			},
			{
				ID: 3, Code: "c3", Role: "Local", Agent: "a3", AgentType: "opencode",
				Machine: "box", Repo: "odea", ToolAccountID: &accLocal, AccountProvider: "local",
				BillingTier: domain.BillingTierLocal, Model: &opus, StartedAt: since,
				InTok: 200_000, Requests: 1, RequestsReported: true,
			},
			{
				ID: 4, Code: "c4", Role: "Unpriced", Agent: "a4", AgentType: "grok",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid, AccountProvider: "xai",
				BillingTier: domain.BillingTierPaid, Model: &unknown, StartedAt: since,
				InTok: 200_000, Requests: 1, RequestsReported: true,
			},
			{
				ID: 5, Code: "c5", Role: "NoUsage", Agent: "a5", AgentType: "gemini",
				Machine: "box", Repo: "odea", ToolAccountID: &accFree, AccountProvider: "google",
				BillingTier: domain.BillingTierFree, Model: &opus, StartedAt: since,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			1: {
				{Bar: 40, Input: 1_000_000, Requests: 1, RequestsReported: true},
				{Bar: 45, Output: 500_000, CacheRead: 2_000_000, CacheWrite: 1_000_000, CacheWriteReported: true, Requests: 4, RequestsReported: true},
			},
			2: {{Bar: 45, Input: 200_000, Requests: 2, RequestsReported: true}},
			3: {{Bar: 45, Input: 200_000, Requests: 1, RequestsReported: true}},
			4: {{Bar: 45, Input: 200_000, Requests: 1, RequestsReported: true}},
		},
	}
	rt := newUsageTestRouter(repo, now, map[int64]domain.SpaceSet{
		1: {AllSpaces: true}, 2: {AllSpaces: true}, 3: {AllSpaces: true}, 4: {AllSpaces: true}, 5: {AllSpaces: true},
	})
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	checkFull := func(label string, costs map[int64]*float64) {
		if c := costs[1]; c == nil || math.Abs(*c-22.4) > 1e-9 {
			t.Fatalf("%s session 1 estimated_cost_usd = %v, want 22.4", label, c)
		}
		if c := costs[2]; c == nil || *c != 0.0 {
			t.Fatalf("%s session 2 estimated_cost_usd = %v, want 0.0", label, c)
		}
		for _, id := range []int64{3, 4, 5} {
			if c := costs[id]; c != nil {
				t.Fatalf("%s session %d estimated_cost_usd = %v, want nil", label, id, *c)
			}
		}
	}

	var apiOut apiv3.UsageResponse
	recAPI := callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage?window=24h")
	if recAPI.Code != http.StatusOK || json.Unmarshal(recAPI.Body.Bytes(), &apiOut) != nil {
		t.Fatalf("GET /api/v3/usage failed: %d %s", recAPI.Code, recAPI.Body.String())
	}
	apiCosts := make(map[int64]*float64, len(apiOut.Sessions))
	for _, s := range apiOut.Sessions {
		apiCosts[s.ID] = s.EstimatedCostUSD
	}
	checkFull("/api/v3/usage", apiCosts)

	var uiOut uiUsageResponse
	recUI := callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage?window=24h")
	if recUI.Code != http.StatusOK || json.Unmarshal(recUI.Body.Bytes(), &uiOut) != nil {
		t.Fatalf("GET /api/v3/ui/usage failed: %d %s", recUI.Code, recUI.Body.String())
	}
	uiCosts := make(map[int64]*float64, len(uiOut.Sessions))
	for _, s := range uiOut.Sessions {
		uiCosts[s.ID] = s.EstimatedCostUSD
	}
	checkFull("/api/v3/ui/usage", uiCosts)

	// Sliced query: both endpoints must compute slice cost ($4.00 for bar 40's 1M input).
	sliceQuery := "?window=24h&slice_from=" + sliceFrom + "&slice_to=" + sliceTo
	var apiSliced apiv3.UsageResponse
	_ = json.Unmarshal(callRouterHandler(t, rt.handleUsage, op, "/api/v3/usage"+sliceQuery).Body.Bytes(), &apiSliced)
	var uiSliced uiUsageResponse
	_ = json.Unmarshal(callRouterHandler(t, rt.handleUIUsageParity, op, "/api/v3/ui/usage"+sliceQuery).Body.Bytes(), &uiSliced)
	if len(apiSliced.Sessions) != 1 || apiSliced.Sessions[0].EstimatedCostUSD == nil || math.Abs(*apiSliced.Sessions[0].EstimatedCostUSD-4.0) > 1e-9 {
		t.Fatalf("sliced /api/v3/usage sessions = %+v, want 4.0", apiSliced.Sessions)
	}
	if len(uiSliced.Sessions) != 1 || uiSliced.Sessions[0].EstimatedCostUSD == nil || math.Abs(*uiSliced.Sessions[0].EstimatedCostUSD-4.0) > 1e-9 {
		t.Fatalf("sliced /api/v3/ui/usage sessions = %+v, want 4.0", uiSliced.Sessions)
	}

	// Row-by-row CostMinutes with split 5m/1h cache writes and >100k prompt multiplier.
	haiku := "claude-haiku-5-5"
	pLow := int64(40_000)
	pHigh := int64(150_000)
	cw5m := int64(1_000_000)
	cw1h := int64(0)
	haikuRepo := &pr2aStubUsageRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 10, Code: "h1", Role: "Haiku", Agent: "a1", AgentType: "claude-code",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid, AccountProvider: "anthropic",
				BillingTier: domain.BillingTierPaid, Model: &haiku, StartedAt: since,
				InTok: 2_000_000, CWTok: 1_000_000, CacheWriteReported: true, Requests: 3, RequestsReported: true,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			10: {
				{Bar: 40, Input: 1_000_000, Requests: 2, RequestsReported: true},
				{Bar: 45, Input: 1_000_000, CacheWrite: 1_000_000, CacheWriteReported: true, Requests: 1, RequestsReported: true},
			},
		},
		costMinutes: map[int64][]domain.UsageCostMinute{
			10: {
				{Bar: 40, Input: 1_000_000, Requests: 2, RequestsReported: true, PromptTokensPerCall: &pLow},
				{Bar: 45, Input: 1_000_000, CacheWrite: 1_000_000, CacheWriteReported: true, CacheWrite5m: &cw5m, CacheWrite1h: &cw1h, Requests: 1, RequestsReported: true, PromptTokensPerCall: &pHigh},
			},
		},
	}
	haikuRT := newUsageTestRouter(haikuRepo, now, map[int64]domain.SpaceSet{10: {AllSpaces: true}})
	var haikuAPI apiv3.UsageResponse
	_ = json.Unmarshal(callRouterHandler(t, haikuRT.handleUsage, op, "/api/v3/usage?window=24h").Body.Bytes(), &haikuAPI)
	if len(haikuAPI.Sessions) != 1 || haikuAPI.Sessions[0].EstimatedCostUSD == nil || math.Abs(*haikuAPI.Sessions[0].EstimatedCostUSD-1.225) > 1e-9 {
		t.Fatalf("haiku /api/v3/usage row-by-row cost = %+v, want 1.225", haikuAPI.Sessions)
	}
	var haikuUISliced uiUsageResponse
	_ = json.Unmarshal(callRouterHandler(t, haikuRT.handleUIUsageParity, op, "/api/v3/ui/usage"+sliceQuery).Body.Bytes(), &haikuUISliced)
	if len(haikuUISliced.Sessions) != 1 || haikuUISliced.Sessions[0].EstimatedCostUSD == nil || math.Abs(*haikuUISliced.Sessions[0].EstimatedCostUSD-0.10) > 1e-9 {
		t.Fatalf("haiku sliced /api/v3/ui/usage cost = %+v, want 0.10", haikuUISliced.Sessions)
	}

	// Paid quota estimates + empirical margin & measure counts on /api/v3/usage and /api/v3/ui/usage
	// (hidden from ActorSession for cross-space isolation).
	resetsAt := now.Add(4 * 24 * time.Hour)
	qRepo := &pr2aStubUsageRepo{
		usageAccounts: []sessionports.UsageAccountRow{
			{ID: accPaid, Provider: "anthropic", Label: "Claude Pro", BillingTier: string(domain.BillingTierPaid)},
		},
		quotaHistory: []domain.QuotaHistorySample{
			{ToolAccountID: accPaid, Provider: "anthropic", Window: "week", Utilization: 10, ResetsAt: &resetsAt, MeasuredAt: since.Add(time.Hour)},
			{ToolAccountID: accPaid, Provider: "anthropic", Window: "week", Utilization: 15, ResetsAt: &resetsAt, MeasuredAt: since.Add(2 * time.Hour)},
			{ToolAccountID: accPaid, Provider: "anthropic", Window: "week", Utilization: 21, ResetsAt: &resetsAt, MeasuredAt: since.Add(3 * time.Hour)},
			{ToolAccountID: accPaid, Provider: "anthropic", Window: "week", Utilization: 25, ResetsAt: &resetsAt, MeasuredAt: since.Add(4 * time.Hour)},
		},
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 21, Code: "q1", Role: "Dev", Agent: "a1", AgentType: "claude-code",
				Machine: "box", Repo: "odea", ToolAccountID: &accPaid, AccountProvider: "anthropic",
				BillingTier: domain.BillingTierPaid, Model: &opus, StartedAt: since,
				InTok: 3_000_000, Requests: 3, RequestsReported: true,
			},
			{
				ID: 22, Code: "q2", Role: "Audit", Agent: "a2", AgentType: "claude-code",
				Machine: "box", Repo: "other", ToolAccountID: &accPaid, AccountProvider: "anthropic",
				BillingTier: domain.BillingTierPaid, Model: &opus, StartedAt: since,
				InTok: 1_000_000, Requests: 1, RequestsReported: true,
			},
		},
		samples: map[int64][]domain.UsageMinuteSample{
			21: {{Bar: 20, Input: 3_000_000, Requests: 3, RequestsReported: true}},
			22: {{Bar: 20, Input: 1_000_000, Requests: 1, RequestsReported: true}},
		},
		costMinutes: map[int64][]domain.UsageCostMinute{
			21: {
				{Minute: since.Add(70 * time.Minute), Bar: 20, Input: 1_000_000, Requests: 1, RequestsReported: true},
				{Minute: since.Add(130 * time.Minute), Bar: 20, Input: 1_000_000, Requests: 1, RequestsReported: true},
				{Minute: since.Add(190 * time.Minute), Bar: 20, Input: 1_000_000, Requests: 1, RequestsReported: true},
			},
			22: {
				{Minute: since.Add(195 * time.Minute), Bar: 20, Input: 1_000_000, Requests: 1, RequestsReported: true},
			},
		},
	}
	qRT := newUsageTestRouter(qRepo, now, map[int64]domain.SpaceSet{
		21: {AllSpaces: true},
		22: {AllSpaces: true},
	})
	var qAPI apiv3.UsageResponse
	_ = json.Unmarshal(callRouterHandler(t, qRT.handleUsage, op, "/api/v3/usage?window=24h&project=odea").Body.Bytes(), &qAPI)
	if len(qAPI.QuotaEstimates) != 1 || qAPI.QuotaEstimates[0].Status != apiv3.QuotaEstimateMeasured ||
		qAPI.QuotaEstimates[0].MeasureCount != 3 || qAPI.QuotaEstimates[0].ErrorMarginPct == nil {
		t.Fatalf("GET /api/v3/usage quota_estimates = %+v", qAPI.QuotaEstimates)
	}
	// Project filter keeps only session 21 (3/4 of account weight -> 11.25% of 15%, not 15%).
	if len(qAPI.Sessions) != 1 || qAPI.Sessions[0].QuotaSharePct == nil || math.Abs(*qAPI.Sessions[0].QuotaSharePct-11.25) > 0.02 ||
		qAPI.Sessions[0].QuotaErrorMarginPct == nil {
		t.Fatalf("filtered session quota_share_pct = %+v, want ~11.25 with margin", qAPI.Sessions)
	}
	var qUI uiUsageResponse
	_ = json.Unmarshal(callRouterHandler(t, qRT.handleUIUsageParity, op, "/api/v3/ui/usage?window=24h").Body.Bytes(), &qUI)
	if len(qUI.QuotaEstimates) != 1 || len(qUI.Sessions) != 2 || qUI.Sessions[0].QuotaErrorMarginPct == nil {
		t.Fatalf("GET /api/v3/ui/usage quota_estimates/margins missing: %+v", qUI.QuotaEstimates)
	}

	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 21}
	var qSessAPI apiv3.UsageResponse
	_ = json.Unmarshal(callRouterHandler(t, qRT.handleUsage, sessActor, "/api/v3/usage?window=24h").Body.Bytes(), &qSessAPI)
	if len(qSessAPI.QuotaEstimates) != 0 {
		t.Fatalf("ActorSession must not receive owner-wide quota_estimates: %+v", qSessAPI.QuotaEstimates)
	}
}

func (r *pr2aStubUsageRepo) ListOwnerKeyUsage(context.Context, int64, []int64, time.Time, time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error) {
	return nil, nil, nil
}
