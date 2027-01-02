package handoff

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type levelChainRepo struct {
	*lot1aOrchRepo
	spawn            *domain.Action
	model, reasoning string
}

func (r *levelChainRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return r.spawn, nil
}

func (r *levelChainRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return r.model, r.reasoning, nil, nil
}

func launchedAs(t *testing.T, params map[string]any) *domain.Action {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return &domain.Action{Parameters: raw, Depth: 1}
}

// A relay keeps the level the session was launched at while it runs the model of that
// launch, from one relay to the next; it follows the model otherwise, and without a
// level; a level named for the handoff wins.
func TestHandoffKeepsTheLevelOfTheLaunch(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	googleID := int64(20)
	util := 10.0
	resets := now.Add(2 * time.Hour)
	repo := &levelChainRepo{lot1aOrchRepo: &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "gemini", ToolAccountID: &googleID,
			Capabilities: []byte(`{"state":"confirmed"}`),
		}},
		toolAccounts: []domain.ToolAccount{{ID: googleID, OwnerUserID: 1, Provider: "google", Label: "Google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid}},
		quotas:       []domain.QuotaWindow{{ToolAccountID: googleID, WindowName: "5h", Scope: "gemini", Utilization: &util, MeasuredAt: now, ResetsAt: &resets}},
	}}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, AgentID: 11, Code: "s501q", Adapter: "gemini", LastSeenAt: now},
		AgentName: "dev", AgentType: "gemini", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{501: sess}}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo
	svc := newTestService(stubTxManager{}, stores, machines, sessions, &recordingEventBus{}, &stubClock{now: now})
	prepare := func(in RequestHandoffInput) preparedHandoff {
		t.Helper()
		in.Reason = "relay"
		prep, err := svc.prepareHandoffLaunch(ctx, sess, in)
		if err != nil {
			t.Fatalf("prepareHandoffLaunch: %v", err)
		}
		return prep
	}
	rankOf := func(prep preparedHandoff) int { return domain.ModelRank("gemini", prep.Model) }

	repo.model = "gemini-4-hydrogen-medium"
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": repo.model, "level": "expert"})
	first := prepare(RequestHandoffInput{})
	if first.Level != "expert" || rankOf(first) != domain.ExpertRank {
		t.Fatalf("first relay: level %q, model %q (rank %d), want expert", first.Level, first.Model, rankOf(first))
	}
	launch := apiv3.SpawnParameters{Tool: first.Tool, Model: &first.Model}
	applyHandoffOptionalParams(&launch, first, 0)
	var next map[string]any
	if raw, err := json.Marshal(launch); err != nil || json.Unmarshal(raw, &next) != nil {
		t.Fatalf("launch parameters: %v", err)
	}
	repo.model, repo.reasoning, repo.spawn = first.Model, first.Reasoning, launchedAs(t, next)
	second := prepare(RequestHandoffInput{})
	if second.Level != "expert" || rankOf(second) != domain.ExpertRank {
		t.Fatalf("second relay: level %q, model %q (rank %d), want expert", second.Level, second.Model, rankOf(second))
	}

	repo.model, repo.reasoning = "gemini-4-hydrogen-medium", ""
	changed := prepare(RequestHandoffInput{})
	if changed.Level != "" || rankOf(changed) != domain.StandardRank {
		t.Fatalf("model changed: level %q, model %q (rank %d), want no level and standard", changed.Level, changed.Model, rankOf(changed))
	}

	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": "gemini-4-hydrogen-medium"})
	plain := prepare(RequestHandoffInput{})
	if plain.Level != "" || rankOf(plain) != domain.StandardRank {
		t.Fatalf("no level: level %q, model %q (rank %d), want no level and standard", plain.Level, plain.Model, rankOf(plain))
	}

	// A level named for the handoff wins; max is never taken back on its own.
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": "gemini-4-hydrogen-medium", "level": "expert"})
	named := prepare(RequestHandoffInput{Level: "basic"})
	if named.Level != "basic" || rankOf(named) != domain.BasicRank {
		t.Fatalf("named level: level %q, model %q (rank %d), want basic", named.Level, named.Model, rankOf(named))
	}
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": "gemini-4-hydrogen-medium", "level": "max"})
	capped := prepare(RequestHandoffInput{})
	if rankOf(capped) != domain.StandardRank || capped.Level != "" {
		t.Fatalf("a max launch level was taken back: model %q (rank %d), level %q recorded", capped.Model, rankOf(capped), capped.Level)
	}
	// A max launch level is not kept; falling asleep deduces the level of the running model instead.
	if kept, _ := svc.keptSetupHandoff(ctx, sess); kept.Level != "standard" {
		t.Fatalf("wake-up kept level %q, want standard (deduced from running model, not max)", kept.Level)
	}

	// A launch that recorded no model cannot be told from a changed one: nothing is kept.
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "level": "expert"})
	if blind := prepare(RequestHandoffInput{}); blind.Level != "" || rankOf(blind) != domain.StandardRank {
		t.Fatalf("launch without a model: level %q, model %q (rank %d), want none and standard", blind.Level, blind.Model, rankOf(blind))
	}

	// The level kept is picked for a tool or an effort named alone, but recorded only when
	// no effort was asked: the model that effort gives may be of another level.
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": "gemini-4-hydrogen-medium", "level": "expert"})
	if byTool := prepare(RequestHandoffInput{Tool: "gemini"}); byTool.Level != "expert" || rankOf(byTool) != domain.ExpertRank {
		t.Fatalf("tool named: level %q, model %q (rank %d), want expert", byTool.Level, byTool.Model, rankOf(byTool))
	}
	if byEffort := prepare(RequestHandoffInput{Reasoning: "high"}); byEffort.Level != "" {
		t.Fatalf("effort named: level %q recorded, want none", byEffort.Level)
	}
	if kept, _ := svc.keptSetupHandoff(ctx, sess); kept.Level != "expert" {
		t.Fatalf("wake-up keeps level %q, want expert", kept.Level)
	}
}

type seatRule struct{ levels domain.SeatLevels }

func (seatRule) ObserveGesture(context.Context, domain.AskedGesture) error { return nil }

func (seatRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (seatRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	return stopped
}

func (rule seatRule) LevelBounds(context.Context, domain.AskedGesture) domain.SeatLevels {
	return rule.levels
}

func TestAHandoffStaysWithinTheLevelsOfItsSeat(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	googleID := int64(20)
	util := 10.0
	resets := now.Add(2 * time.Hour)
	repo := &levelChainRepo{lot1aOrchRepo: &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "gemini", ToolAccountID: &googleID,
			Capabilities: []byte(`{"state":"confirmed"}`),
		}},
		toolAccounts: []domain.ToolAccount{{ID: googleID, OwnerUserID: 1, Provider: "google", Label: "Google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid}},
		quotas:       []domain.QuotaWindow{{ToolAccountID: googleID, WindowName: "5h", Scope: "gemini", Utilization: &util, MeasuredAt: now, ResetsAt: &resets}},
	}}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, AgentID: 11, Code: "s501q", Adapter: "gemini", LastSeenAt: now},
		AgentName: "dev", AgentType: "gemini", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo
	svc := newTestService(stubTxManager{}, stores, machines, &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{501: sess}}, &recordingEventBus{}, &stubClock{now: now})
	repo.model = "gemini-4-hydrogen-medium"
	for name, tc := range map[string]struct {
		launched, want string
		levels         domain.SeatLevels
		ownerChose     bool
	}{
		"above the seat":     {launched: "expert", levels: domain.SeatLevels{Highest: domain.CognitiveLevelStandard}, want: "standard"},
		"below the seat":     {launched: "standard", levels: domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}, want: "expert"},
		"named by the owner": {launched: "expert", levels: domain.SeatLevels{Highest: domain.CognitiveLevelStandard}, ownerChose: true, want: "expert"},
	} {
		svc.gestures = seatRule{tc.levels}
		repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": repo.model, "level": tc.launched})
		prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay", OwnerChose: tc.ownerChose})
		if err != nil || prep.Level != tc.want {
			t.Errorf("%s: level %q, model %q, %v, want %q", name, prep.Level, prep.Model, err, tc.want)
			continue
		}
		if moved := tc.want != tc.launched; moved != (prep.LevelFallback != nil && prep.LevelFallback.Obtained == tc.want) {
			t.Errorf("%s: fallback %+v", name, prep.LevelFallback)
		}
	}
}

func boundedHandoffService(t *testing.T, installed, launched string) (*Service, domain.SessionDetail) {
	t.Helper()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	googleID := int64(20)
	util := 10.0
	resets := now.Add(2 * time.Hour)
	repo := &levelChainRepo{lot1aOrchRepo: &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "gemini", ToolAccountID: &googleID, Capabilities: []byte(installed),
		}},
		toolAccounts: []domain.ToolAccount{{ID: googleID, OwnerUserID: 1, Provider: "google", Label: "Google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid}},
		quotas:       []domain.QuotaWindow{{ToolAccountID: googleID, WindowName: "5h", Scope: "gemini", Utilization: &util, MeasuredAt: now, ResetsAt: &resets}},
	}, model: "gemini-4-hydrogen-medium"}
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": repo.model, "level": launched})
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, AgentID: 11, Code: "s501q", Adapter: "gemini", LastSeenAt: now},
		AgentName: "dev", AgentType: "gemini", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo
	return newTestService(stubTxManager{}, stores, machines, &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{501: sess}}, &recordingEventBus{}, &stubClock{now: now}), sess
}

func TestAHandoffWaitsWhenNoModelIsWithinTheLevels(t *testing.T) {
	svc, sess := boundedHandoffService(t, `{"state":"confirmed","models":["gemini-4-hydrogen-medium"]}`, "expert")
	svc.gestures = seatRule{domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}}
	prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay"})
	if !stopsPreparation(err) {
		t.Fatalf("model %q, %v: want the replacement to wait", prep.Model, err)
	}
}

func TestAHandoffReplacesAModelOfUnknownLevelNamedByAnAgent(t *testing.T) {
	svc, sess := boundedHandoffService(t, `{"state":"confirmed"}`, "standard")
	svc.gestures = seatRule{domain.SeatLevels{Highest: domain.CognitiveLevelStandard}}
	prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay", Model: "gemini-mystery"})
	if err != nil || prep.Model == "gemini-mystery" || prep.LevelFallback == nil || prep.LevelFallback.Obtained != "standard" {
		t.Fatalf("model %q, fallback %+v, %v", prep.Model, prep.LevelFallback, err)
	}
}

func TestAHandoffNeverGoesBelowAMinimumOfMax(t *testing.T) {
	svc, sess := boundedHandoffService(t, `{"state":"confirmed"}`, "expert")
	svc.gestures = seatRule{domain.SeatLevels{Lowest: domain.CognitiveLevelMax, Highest: domain.CognitiveLevelMax}}
	prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay", Level: "basic"})
	if err != nil || prep.Level == "basic" {
		t.Fatalf("level %q, model %q, %v: want the level of the replaced session", prep.Level, prep.Model, err)
	}
}

func TestAnExpiredNoteIsNotRescuedOutsideTheLevels(t *testing.T) {
	svc, sess := boundedHandoffService(t, `{"state":"confirmed","models":["gemini-4-hydrogen-medium"]}`, "expert")
	svc.gestures = seatRule{domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}}
	stored := handoffParameters{Tool: "gemini", Model: "gemini-4-hydrogen-medium"}
	prep, err := svc.rescueHandoffSetup(context.Background(), sess, domain.Handoff{Reason: "relay"}, stored)
	if !stopsPreparation(err) {
		t.Fatalf("model %q, %v: want no launch", prep.Model, err)
	}
}
