package handoff

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type recordedStageLine struct {
	content   string
	eventData map[string]any
}

type hibernateWakeTestRepo struct {
	*levelChainRepo
	overrides    []domain.UserLevelOverride
	levelChoices []domain.LevelModelChoice
	stageLines   []recordedStageLine
	// successors maps a session to the successor it relayed to.
	successors map[int64]int64
}

func (r *hibernateWakeTestRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return r.overrides, nil
}

func (r *hibernateWakeTestRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return r.levelChoices, nil
}

func (r *hibernateWakeTestRepo) GetActionByID(_ context.Context, actionID int64) (domain.Action, error) {
	for _, act := range r.createdActions {
		if act.ID == actionID {
			return act, nil
		}
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *hibernateWakeTestRepo) ListHibernatedHandoffIDsForThread(_ context.Context, _ int64, excludeSessionID *int64) ([]int64, error) {
	var ids []int64
	for _, h := range r.handoffs {
		if h.State != domain.HandoffStateHibernated {
			continue
		}
		if excludeSessionID != nil && h.SessionID == *excludeSessionID {
			continue
		}
		ids = append(ids, h.ID)
	}
	return ids, nil
}

// ListHibernatedHandoffIDsForSessionLine follows successors from the session,
// transitively, and returns the hibernated handoffs of that line (sorted).
func (r *hibernateWakeTestRepo) ListHibernatedHandoffIDsForSessionLine(_ context.Context, _ int64, sessionID int64) ([]int64, error) {
	line := map[int64]bool{sessionID: true}
	for grew := true; grew; {
		grew = false
		for from, to := range r.successors {
			if line[from] && !line[to] {
				line[to] = true
				grew = true
			}
		}
	}
	var ids []int64
	for _, h := range r.handoffs {
		if h.State == domain.HandoffStateHibernated && line[h.SessionID] {
			ids = append(ids, h.ID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (r *hibernateWakeTestRepo) ClaimHibernatedHandoffForLaunch(_ context.Context, handoffID int64, dueAt time.Time) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID && h.State == domain.HandoffStateHibernated {
			h.State = domain.HandoffStateLaunch
			h.DueAt = &dueAt
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrConflict
}

func (r *hibernateWakeTestRepo) SetHandoffLaunchAction(_ context.Context, handoffID, actionID int64) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			aid := actionID
			h.ActionID = &aid
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *hibernateWakeTestRepo) PostHandoffStageLines(_ context.Context, _ int64, content string, eventData []byte, _ time.Time) ([]domain.HandoffTransferredThread, error) {
	var decoded map[string]any
	_ = json.Unmarshal(eventData, &decoded)
	r.stageLines = append(r.stageLines, recordedStageLine{content: content, eventData: decoded})
	return []domain.HandoffTransferredThread{{ThreadID: 77, MessageID: int64(len(r.stageLines))}}, nil
}

// rollbackTxManager snapshots the repo's handoffs map and restores it when fn
// returns an error, mirroring real transaction rollback on refused wake-ups.
type rollbackTxManager struct {
	repo *hibernateWakeTestRepo
}

func (m rollbackTxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	snapshot := make(map[int64]domain.Handoff, len(m.repo.handoffs))
	maps.Copy(snapshot, m.repo.handoffs)
	if err := fn(ctx); err != nil {
		m.repo.handoffs = snapshot
		return err
	}
	return nil
}

func (m rollbackTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(ctx context.Context) error) error {
	return m.WithinTx(ctx, fn)
}

type wakeTestHarness struct {
	ctx      context.Context
	now      time.Time
	repo     *hibernateWakeTestRepo
	sess     domain.SessionDetail
	sessions *lot1aSessionRepo
	svc      *Service
	anthID   int64
	googID   int64
	anthPct  float64
	googPct  float64
}

func newWakeTestHarness(t *testing.T, model, reasoning string, adapt ...func(*testStores, *hibernateWakeTestRepo)) *wakeTestHarness {
	t.Helper()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	anthID, googID := int64(10), int64(20)
	anthPct, googPct := 20.0, 40.0
	resets := now.Add(2 * time.Hour)
	base := &lot1aOrchRepo{
		installations: []domain.Installation{
			{
				ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code", ToolAccountID: &anthID,
				Capabilities: []byte(`{"state":"confirmed"}`),
			},
			{
				ID: 2, MachineID: 10, MachineName: "devbox", Tool: "gemini", ToolAccountID: &googID,
				Capabilities: []byte(`{"state":"confirmed"}`),
			},
		},
		toolAccounts: []domain.ToolAccount{
			{ID: anthID, OwnerUserID: 1, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: googID, OwnerUserID: 1, Provider: "google", Label: "Google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		},
		quotas: []domain.QuotaWindow{
			{ToolAccountID: anthID, WindowName: "5h", Scope: "", Utilization: &anthPct, MeasuredAt: now, ResetsAt: &resets},
			{ToolAccountID: googID, WindowName: "5h", Scope: "", Utilization: &googPct, MeasuredAt: now, ResetsAt: &resets},
		},
		handoffs: make(map[int64]domain.Handoff),
	}
	repo := &hibernateWakeTestRepo{
		levelChainRepo: &levelChainRepo{
			lot1aOrchRepo: base,
			model:         model,
			reasoning:     reasoning,
		},
	}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 601, AgentID: 11, Code: "s601w", Adapter: "claude-code", LastSeenAt: now},
		AgentName: "dev", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{sess.ID: sess}}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo.levelChainRepo
	stores.Actions = repo
	stores.accounts.LevelOverrides, stores.accounts.Levels, stores.launches.Actions, stores.accounts.Actions = repo, repo, repo, repo
	stores.WarmHibernate = repo
	for _, change := range adapt {
		change(&stores, repo)
	}
	svc := newTestService(rollbackTxManager{repo: repo}, stores, machines, sessions, &recordingEventBus{}, &stubClock{now: now})
	return &wakeTestHarness{
		ctx:      context.Background(),
		now:      now,
		repo:     repo,
		sess:     sess,
		sessions: sessions,
		svc:      svc,
		anthID:   anthID,
		googID:   googID,
		anthPct:  anthPct,
		googPct:  googPct,
	}
}

func (h *wakeTestHarness) seedHibernated(t *testing.T, params map[string]any) int64 {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	const handoffID = int64(900)
	h.repo.handoffs[h.sess.ID] = domain.Handoff{
		ID:              handoffID,
		SessionID:       h.sess.ID,
		AgentID:         h.sess.AgentID,
		State:           domain.HandoffStateHibernated,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "owner@odea",
		Parameters:      raw,
		HandoffNote:     "Resume cleanly.",
		Reason:          "warm hibernate",
		TriggerKind:     domain.HandoffTriggerHibernate,
	}
	return handoffID
}

func (h *wakeTestHarness) setQuotas(anthUtil, googUtil float64) {
	resets := h.now.Add(2 * time.Hour)
	h.repo.quotas = []domain.QuotaWindow{
		{ToolAccountID: h.anthID, WindowName: "5h", Scope: "", Utilization: &anthUtil, MeasuredAt: h.now, ResetsAt: &resets},
		{ToolAccountID: h.googID, WindowName: "5h", Scope: "", Utilization: &googUtil, MeasuredAt: h.now, ResetsAt: &resets},
	}
}

func (h *wakeTestHarness) lastSpawnParams(t *testing.T) map[string]any {
	t.Helper()
	if len(h.repo.createdActions) == 0 {
		t.Fatal("expected a spawn action to be created")
	}
	act := h.repo.createdActions[len(h.repo.createdActions)-1]
	var out map[string]any
	if err := json.Unmarshal(act.Parameters, &out); err != nil {
		t.Fatalf("unmarshal spawn action parameters: %v", err)
	}
	return out
}

func TestWarmHibernateWake_ModelRemovedFromAutomaticPicks(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	// While asleep, the stored expert model (Opus, one line per tool now) is removed
	// from automatic picks on Claude Code and on Gemini, while gemini-4-neon-xhigh
	// still serves expert.
	h.repo.overrides = []domain.UserLevelOverride{
		{Tool: "claude-code", ModelID: "claude-opus-5-6", Rank: 0},
		{Tool: "claude-code", ModelID: "claude-opus-5-5", Rank: 0},
		{Tool: "gemini", ModelID: "claude-opus-5-5", Rank: 0},
	}
	h.seedHibernated(t, map[string]any{
		"tool":      "claude-code",
		"model":     "claude-opus-5-5",
		"reasoning": "high",
		"level":     "expert",
		"depth":     1,
	})

	woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	if err != nil {
		t.Fatalf("WakeHibernatedHandoffsForThread: %v", err)
	}
	if woken != 1 {
		t.Fatalf("woken = %d, want 1", woken)
	}
	spawn := h.lastSpawnParams(t)
	if spawn["tool"] != "gemini" || spawn["model"] != "gemini-4-neon-xhigh" {
		t.Fatalf("spawned tool=%v model=%v, want gemini / gemini-4-neon-xhigh (not removed model)", spawn["tool"], spawn["model"])
	}
	if spawn["level"] != "expert" {
		t.Fatalf("spawned level = %v, want expert", spawn["level"])
	}

	// The launch_requested thread line announces the tool and model change.
	if len(h.repo.stageLines) != 1 {
		t.Fatalf("stage lines = %d, want 1", len(h.repo.stageLines))
	}
	handoffField, _ := h.repo.stageLines[0].eventData["handoff"].(map[string]any)
	changes, _ := handoffField["changes"].(map[string]any)
	if changes["tool"] == nil || changes["model"] == nil {
		t.Fatalf("thread line must announce tool and model changes, got %+v", handoffField)
	}
}

func TestWarmHibernateWake_AnotherSubscriptionAheadAtSameLevel(t *testing.T) {
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	// Google has much more room than Anthropic at the advanced level.
	h.setQuotas(85.0, 10.0)
	h.seedHibernated(t, map[string]any{
		"tool":      "claude-code",
		"model":     "claude-sonnet-5-5",
		"reasoning": "medium",
		"level":     "advanced",
		"depth":     1,
	})

	woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	if err != nil {
		t.Fatalf("WakeHibernatedHandoffsForThread: %v", err)
	}
	if woken != 1 {
		t.Fatalf("woken = %d, want 1", woken)
	}
	spawn := h.lastSpawnParams(t)
	if spawn["tool"] != "gemini" || spawn["model"] != "gemini-4-neon-high" {
		t.Fatalf("spawned tool=%v model=%v, want gemini / gemini-4-neon-high", spawn["tool"], spawn["model"])
	}
	if spawn["level"] != "advanced" {
		t.Fatalf("spawned level = %v, want advanced", spawn["level"])
	}
	handoffField, _ := h.repo.stageLines[0].eventData["handoff"].(map[string]any)
	changes, _ := handoffField["changes"].(map[string]any)
	if changes["tool"] == nil || changes["model"] == nil {
		t.Fatalf("thread line must announce tool and model changes, got %+v", handoffField)
	}
}

func TestWarmHibernateWake_EmptyLevel(t *testing.T) {
	// 1. Falling asleep without a launch level deduces the level from the running model.
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	if kept, _ := h.svc.keptSetupHandoff(h.ctx, h.sess); kept.Level != "expert" {
		t.Fatalf("keptSetupHandoff deduced level = %q, want expert", kept.Level)
	}

	// 2. Falling asleep on an unknown model stores an empty level.
	hUnknown := newWakeTestHarness(t, "unknown-model", "")
	if kept, _ := hUnknown.svc.keptSetupHandoff(hUnknown.ctx, hUnknown.sess); kept.Level != "" {
		t.Fatalf("keptSetupHandoff on unknown model = %q, want empty", kept.Level)
	}

	// 3. Waking up with empty level and unknown model defaults to standard.
	hUnknown.setQuotas(85.0, 10.0)
	hUnknown.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"model": "unknown-model",
		"level": "",
		"depth": 1,
	})
	woken, err := hUnknown.svc.WakeHibernatedHandoffsForThread(hUnknown.ctx, 77, nil)
	if err != nil || woken != 1 {
		t.Fatalf("wake with empty level / unknown model: woken=%d err=%v", woken, err)
	}
	spawn := hUnknown.lastSpawnParams(t)
	if spawn["tool"] != "gemini" || spawn["model"] != "gemini-4-hydrogen-medium" || spawn["level"] != "standard" {
		t.Fatalf("spawned = (%v, %v, %v), want (gemini, gemini-4-hydrogen-medium, standard)", spawn["tool"], spawn["model"], spawn["level"])
	}
}

func TestWarmHibernateWake_NothingAvailableStaysAsleep(t *testing.T) {
	// Case A: all subscriptions out of credit (100%).
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	h.setQuotas(100.0, 100.0)
	h.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"model": "claude-sonnet-5-5",
		"level": "advanced",
		"depth": 1,
	})

	woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	if err == nil || woken != 0 {
		t.Fatalf("out of credit wake = (%d, %v), want (0, non-nil error saying why)", woken, err)
	}
	if len(h.repo.createdActions) != 0 {
		t.Fatalf("expected 0 spawn actions when nothing available, got %d", len(h.repo.createdActions))
	}
	if got := h.repo.handoffs[h.sess.ID].State; got != domain.HandoffStateHibernated {
		t.Fatalf("handoff state = %q, want hibernated", got)
	}

	// Case B: all accounts manual-only (nothing eligible for automatic arbitration).
	hManual := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	for i := range hManual.repo.toolAccounts {
		hManual.repo.toolAccounts[i].ManualOnly = true
	}
	hManual.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"model": "claude-sonnet-5-5",
		"level": "advanced",
		"depth": 1,
	})

	woken, err = hManual.svc.WakeHibernatedHandoffsForThread(hManual.ctx, 77, nil)
	if err == nil || woken != 0 {
		t.Fatalf("manual-only wake = (%d, %v), want (0, non-nil error saying why)", woken, err)
	}
	if len(hManual.repo.createdActions) != 0 {
		t.Fatalf("expected 0 spawn actions when manual-only, got %d", len(hManual.repo.createdActions))
	}
	if got := hManual.repo.handoffs[hManual.sess.ID].State; got != domain.HandoffStateHibernated {
		t.Fatalf("handoff state = %q, want hibernated", got)
	}
}

func TestWarmHibernateWake_OldStoredHandoff(t *testing.T) {
	// 1. Old stored handoff with known model and effort, no "level" field: deduces expert.
	hKnown := newWakeTestHarness(t, "claude-opus-5-5", "high")
	hKnown.setQuotas(80.0, 15.0)
	hKnown.seedHibernated(t, map[string]any{
		"tool":      "claude-code",
		"model":     "claude-opus-5-5",
		"reasoning": "high",
		"depth":     1,
	})

	woken, err := hKnown.svc.WakeHibernatedHandoffsForThread(hKnown.ctx, 77, nil)
	if err != nil || woken != 1 {
		t.Fatalf("old stored handoff (known model): woken=%d err=%v", woken, err)
	}
	spawnKnown := hKnown.lastSpawnParams(t)
	// Equal quotas on Google break ties by declared quota order ("gemini" before "claude-gpt", #2740).
	if spawnKnown["tool"] != "gemini" || spawnKnown["model"] != "gemini-4-neon-xhigh" || spawnKnown["level"] != "expert" {
		t.Fatalf("old stored handoff (known model) spawned = (%v, %v, %v), want (gemini, gemini-4-neon-xhigh, expert)",
			spawnKnown["tool"], spawnKnown["model"], spawnKnown["level"])
	}

	// 2. Old stored handoff with neither "model" nor "level": falls back to standard.
	hBare := newWakeTestHarness(t, "", "")
	hBare.setQuotas(80.0, 15.0)
	hBare.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"depth": 1,
	})

	woken, err = hBare.svc.WakeHibernatedHandoffsForThread(hBare.ctx, 77, nil)
	if err != nil || woken != 1 {
		t.Fatalf("old stored handoff (bare): woken=%d err=%v", woken, err)
	}
	spawnBare := hBare.lastSpawnParams(t)
	if spawnBare["tool"] != "gemini" || spawnBare["model"] != "gemini-4-hydrogen-medium" || spawnBare["level"] != "standard" {
		t.Fatalf("old stored handoff (bare) spawned = (%v, %v, %v), want (gemini, gemini-4-hydrogen-medium, standard)",
			spawnBare["tool"], spawnBare["model"], spawnBare["level"])
	}
}

func TestWakeHibernatedLineOfSession_RelayedSuccessorOnly(t *testing.T) {
	// Session 601 asked a card and relayed to 602, which went to sleep. Session 603
	// is another hibernated session of the same thread, outside that line.
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	h.setQuotas(85.0, 10.0)
	h.repo.successors = map[int64]int64{601: 602}
	for _, id := range []int64{602, 603} {
		sess := h.sess
		sess.ID, sess.AgentID, sess.Code = id, id+10, "s"+fmt.Sprint(id)
		h.sessions.sessions[id] = sess
	}
	raw, err := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced", "depth": 1})
	if err != nil {
		t.Fatal(err)
	}
	h.repo.handoffs[602] = domain.Handoff{ID: 902, SessionID: 602, AgentID: 612, State: domain.HandoffStateHibernated,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Parameters: raw,
		HandoffNote: "Resume cleanly.", Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate}
	h.repo.handoffs[603] = domain.Handoff{ID: 903, SessionID: 603, AgentID: 613, State: domain.HandoffStateHibernated,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Parameters: raw,
		HandoffNote: "Resume cleanly.", Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate}

	woken, err := h.svc.WakeHibernatedLineOfSession(h.ctx, 77, 601)
	if err != nil || woken != 1 {
		t.Fatalf("WakeHibernatedLineOfSession = (%d, %v), want (1, nil)", woken, err)
	}
	if got := h.lastSpawnParams(t)["predecessor_session_id"]; got != float64(602) {
		t.Fatalf("spawned from predecessor %v, want the relayed successor 602", got)
	}
	if got := h.repo.handoffs[603].State; got != domain.HandoffStateHibernated {
		t.Fatalf("session 603 outside the line = %q, want still hibernated", got)
	}
}

func TestWarmHibernateWake_SameAccountHealthyScopeWhenOldScopeExhausted(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
	harness.repo.installations = harness.repo.installations[1:]
	harness.repo.toolAccounts = harness.repo.toolAccounts[1:]
	full, healthy := 100.0, 10.0
	resets := harness.now.Add(2 * time.Hour)
	harness.repo.quotas = []domain.QuotaWindow{
		{ToolAccountID: harness.googID, WindowName: "5h", Scope: "claude-gpt", Utilization: &full, MeasuredAt: harness.now, ResetsAt: &resets},
		{ToolAccountID: harness.googID, WindowName: "5h", Scope: "gemini", Utilization: &healthy, MeasuredAt: harness.now, ResetsAt: &resets},
	}
	harness.seedHibernated(t, map[string]any{
		"tool":  "gemini",
		"model": "claude-opus-5-5",
		"level": "standard",
		"depth": 1,
	})

	woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
	if err != nil || woken != 1 {
		t.Fatalf("wake with exhausted claude-gpt scope = (%d, %v), want (1, nil)", woken, err)
	}
	spawn := harness.lastSpawnParams(t)
	if spawn["tool"] != "gemini" || spawn["model"] != "gemini-4-hydrogen-medium" {
		t.Fatalf("spawned (%v, %v), want (gemini, gemini-4-hydrogen-medium) on healthy scope of same Google account",
			spawn["tool"], spawn["model"])
	}
}

func TestWarmHibernateWake_InheritedPromptCacheFollowsTheTool(t *testing.T) {
	session, subscription := apiv3.PromptCacheOriginSession, apiv3.PromptCacheOriginSubscription
	for _, scenario := range []struct {
		name        string
		origin      apiv3.PromptCacheOrigin
		current     domain.CacheWriteTTL
		claude, gem float64
		tool, want  string
	}{
		{"session choice stays on the same tool", session, domain.CacheWriteTTL1h, 10, 85, "claude-code", "5m"},
		{"tool without choices drops it", session, "", 85, 10, "gemini", ""},
		{"subscription value follows the current setting", subscription, domain.CacheWriteTTL1h, 10, 85, "claude-code", "1h"},
		{"subscription back to tool default", subscription, "", 10, 85, "claude-code", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
			harness.setQuotas(scenario.claude, scenario.gem)
			harness.repo.toolAccounts[0].PromptCacheTTL = scenario.current
			harness.repo.spawn = launchedAs(t, map[string]any{"prompt_cache_ttl": "5m", "prompt_cache_origin": scenario.origin})
			harness.seedHibernated(t, map[string]any{
				"tool":                "claude-code",
				"model":               "claude-sonnet-5-5",
				"reasoning":           "medium",
				"level":               "advanced",
				"prompt_cache_ttl":    "5m",
				"prompt_cache_origin": scenario.origin,
				"depth":               1,
			})

			woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
			if err != nil || woken != 1 {
				t.Fatalf("woken = %d, err = %v, want 1 woken", woken, err)
			}
			spawn := harness.lastSpawnParams(t)
			got, _ := spawn["prompt_cache_ttl"].(string)
			if spawn["tool"] != scenario.tool || got != scenario.want {
				t.Fatalf("spawned tool=%v prompt_cache_ttl=%q, want %s / %q", spawn["tool"], got, scenario.tool, scenario.want)
			}
		})
	}
}
