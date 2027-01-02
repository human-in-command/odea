package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type fallbackTestRepo struct {
	*hibernateWakeTestRepo
	refusals       []domain.LaunchRefusal
	nextRefusalID  int64
	abandonedCause map[int64]domain.HandoffAbandonCause
	resolvedH      []int64
	resolvedS      []int64
	lockedOverride *domain.Handoff
}

func newFallbackTestRepo(base *levelChainRepo) *fallbackTestRepo {
	return &fallbackTestRepo{
		hibernateWakeTestRepo: &hibernateWakeTestRepo{
			levelChainRepo: base,
		},
		nextRefusalID:  1,
		abandonedCause: make(map[int64]domain.HandoffAbandonCause),
	}
}

func (r *fallbackTestRepo) GetHandoffForLaunchRetry(_ context.Context, handoffID, expectedActionID int64) (domain.Handoff, error) {
	if r.lockedOverride != nil && r.lockedOverride.ID == handoffID && r.lockedOverride.ActionID != nil && *r.lockedOverride.ActionID == expectedActionID {
		return *r.lockedOverride, nil
	}
	for _, h := range r.handoffs {
		if h.ID == handoffID && h.State == domain.HandoffStateLaunch && h.ActionID != nil && *h.ActionID == expectedActionID {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrConflict
}

func (r *fallbackTestRepo) RepointHandoffFallbackLaunch(_ context.Context, handoffID, newActionID int64, parameters []byte, dueAt time.Time) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID && h.State == domain.HandoffStateLaunch {
			aid := newActionID
			h.ActionID = &aid
			h.Parameters = append([]byte(nil), parameters...)
			h.DueAt = &dueAt
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrConflict
}

func (r *fallbackTestRepo) RestoreHibernatedHandoff(_ context.Context, handoffID int64, parameters []byte) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID && h.State == domain.HandoffStateLaunch && h.TriggerKind == domain.HandoffTriggerHibernate {
			h.State = domain.HandoffStateHibernated
			h.ActionID = nil
			h.DueAt = nil
			h.Parameters = append([]byte(nil), parameters...)
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrConflict
}

func (r *fallbackTestRepo) UpdateHandoffParameters(_ context.Context, handoffID int64, parameters []byte) error {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.Parameters = append([]byte(nil), parameters...)
			r.handoffs[sid] = h
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *fallbackTestRepo) AbandonHandoff(_ context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.State = domain.HandoffStateAbandoned
			h.Reason = reason
			h.AbandonedAt = &now
			r.handoffs[sid] = h
			r.abandonedCause[handoffID] = cause
			return true, nil
		}
	}
	return false, nil
}

func (r *fallbackTestRepo) RecordLaunchRefusal(_ context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error) {
	refusal.ID = r.nextRefusalID
	r.nextRefusalID++
	r.refusals = append(r.refusals, refusal)
	return refusal, nil
}

func (r *fallbackTestRepo) MarkLaunchRefusalSeen(_ context.Context, _, refusalID int64, seenAt time.Time) (domain.LaunchRefusal, error) {
	for i := range r.refusals {
		if r.refusals[i].ID == refusalID {
			r.refusals[i].SeenAt = &seenAt
			return r.refusals[i], nil
		}
	}
	return domain.LaunchRefusal{}, domain.ErrNotFound
}

func (r *fallbackTestRepo) ResolveLaunchRefusalsForHandoff(_ context.Context, handoffID int64, _ time.Time) error {
	r.resolvedH = append(r.resolvedH, handoffID)
	return nil
}

func (r *fallbackTestRepo) ResolveLaunchRefusalsForSession(_ context.Context, sessionID int64, _ time.Time) error {
	r.resolvedS = append(r.resolvedS, sessionID)
	return nil
}

func newFallbackTestEnv(t *testing.T, now time.Time) (*Service, *fallbackTestRepo, domain.SessionDetail) {
	t.Helper()
	anthID, openaiID := int64(101), int64(102)
	util := 10.0
	resets := now.Add(2 * time.Hour)
	claudeCaps := []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app","to_approve":true}],"models":[{"id":"claude-sonnet-4-6","default":true,"account":"anthropic"}]}`)
	codexCaps := []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"gpt-5.4","default":true,"account":"openai"}]}`)
	orch := &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, MachineName: "workstation", Tool: "claude-code", ToolAccountID: &anthID, Capabilities: claudeCaps},
			{ID: 2, MachineID: 10, MachineName: "workstation", Tool: "codex", ToolAccountID: &openaiID, Capabilities: codexCaps},
		},
		choices: []domain.InventoryChoice{
			{Kind: string(domain.ChoiceKindRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTrustedRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "claude-code", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "codex", State: domain.ChoiceStateConfirmed},
		},
		toolAccounts: []domain.ToolAccount{
			{ID: anthID, OwnerUserID: 7, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: openaiID, OwnerUserID: 7, Provider: "openai", Label: "Codex", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		},
		quotas: []domain.QuotaWindow{
			{ToolAccountID: anthID, WindowName: "5h", Scope: "", Utilization: &util, MeasuredAt: now, ResetsAt: &resets},
			{ToolAccountID: openaiID, WindowName: "5h", Scope: "", Utilization: &util, MeasuredAt: now, ResetsAt: &resets},
		},
		handoffs: make(map[int64]domain.Handoff),
	}
	base := &levelChainRepo{
		lot1aOrchRepo: orch,
		model:         "claude-sonnet-4-6",
		reasoning:     "medium",
	}
	repo := newFallbackTestRepo(base)
	repo.levelChoices = []domain.LevelModelChoice{
		{Tool: "claude-code", Provider: "anthropic", LevelRank: domain.StandardRank, ModelID: "claude-sonnet-4-6", Default: true},
		{Tool: "codex", Provider: "openai", LevelRank: domain.StandardRank, ModelID: "gpt-5.4"},
	}
	sess := domain.SessionDetail{
		Session:     domain.Session{ID: 50, AgentID: 5, Code: "ab12c", Adapter: "claude-code", CWD: "/srv/app", LastSeenAt: now},
		AgentName:   "claude",
		AgentType:   "claude-code",
		Repo:        "app",
		MachineID:   10,
		MachineName: "workstation",
		OwnerUserID: 7,
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"workstation": {ID: 10, OwnerUserID: 7, Name: "workstation"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{sess.ID: sess}}
	stores := lot1aStores(orch)
	stores.HandoffInventory = repo.levelChainRepo
	stores.Actions = repo
	stores.Handoffs = repo
	stores.WarmHibernate = repo
	stores.Sleeping = repo
	stores.LaunchFallback = repo
	stores.LaunchRefusals = repo
	stores.accounts.LevelOverrides = repo
	stores.accounts.Levels = repo
	stores.accounts.Actions = repo
	stores.launches.Actions = repo
	svc := newTestService(stubTxManager{}, stores, machines, sessions, &recordingEventBus{}, &stubClock{now: now})
	return svc, repo, sess
}

func TestRequestHandoffPreventivelySkipsUnapprovedToolOnAutoChoice(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, _, sess := newFallbackTestEnv(t, now)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	handoff, err := svc.RequestHandoff(context.Background(), actor, sess.ID, RequestHandoffInput{
		Reason:      "auto relay",
		TriggerKind: domain.HandoffTriggerAuto,
		Level:       "standard",
	})
	if err != nil {
		t.Fatalf("auto RequestHandoff failed: %v", err)
	}
	params := readHandoffParameters(handoff.Parameters)
	if params.Tool != "codex" {
		t.Fatalf("picked tool = %q, want codex (skipping unapproved claude-code)", params.Tool)
	}
}

func TestRequestHandoffNeverSilentlyReplacesExplicitTool(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, _, sess := newFallbackTestEnv(t, now)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	_, err := svc.RequestHandoff(context.Background(), actor, sess.ID, RequestHandoffInput{
		Reason: "explicit claude",
		Tool:   "claude-code",
	})
	if err == nil {
		t.Fatal("expected refusal for explicit unapproved tool")
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeRepositoryNeedsApproval {
		t.Fatalf("err = %v, want refusal %s", err, apiv3.CodeRepositoryNeedsApproval)
	}
}

func TestRetryRejectedHandoffLaunchRetriesNextToolAndAbandonsWhenExhausted(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newFallbackTestEnv(t, now)
	repo.choices = append(repo.choices, domain.InventoryChoice{
		Kind: string(domain.ChoiceKindRepository), Key: "/srv/app", State: domain.ChoiceStateConfirmed,
	})
	firstActionID := int64(500)
	firstParams, _ := json.Marshal(apiv3.SpawnParameters{Tool: "claude-code"})
	repo.createdActions = append(repo.createdActions, domain.Action{
		ID:         firstActionID,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateRejected,
		Parameters: firstParams,
	})
	hpJSON, _ := json.Marshal(handoffParameters{
		Tool:   "claude-code",
		Level:  "standard",
		Choice: domain.ChoiceOdea,
	})
	repo.handoffs[sess.ID] = domain.Handoff{
		ID:          77,
		SessionID:   sess.ID,
		AgentID:     sess.AgentID,
		State:       domain.HandoffStateLaunch,
		TriggerKind: domain.HandoffTriggerAuto,
		ActionID:    &firstActionID,
		HandoffNote: "Keep working on #3703.",
		Parameters:  hpJSON,
	}

	handled, err := svc.RetryRejectedHandoffLaunch(context.Background(), 77, firstActionID, "repository_needs_approval", "host rejected claude")
	if err != nil || !handled {
		t.Fatalf("first RetryRejectedHandoffLaunch = (%v, %v), want (true, nil)", handled, err)
	}
	handoff := repo.handoffs[sess.ID]
	if handoff.State != domain.HandoffStateLaunch {
		t.Fatalf("state after first fallback = %q, want launch", handoff.State)
	}
	if handoff.ActionID == nil || *handoff.ActionID == firstActionID {
		t.Fatalf("action_id not repointed: %v", handoff.ActionID)
	}
	secondActionID := *handoff.ActionID
	params := readHandoffParameters(handoff.Parameters)
	if params.Tool != "codex" || !slices.Equal(params.TriedTools, []string{"claude-code"}) {
		t.Fatalf("repointed params = %+v, want tool=codex tried=[claude-code]", params)
	}

	handled, err = svc.RetryRejectedHandoffLaunch(context.Background(), 77, secondActionID, "launch_refused", "host rejected codex")
	if err != nil || !handled {
		t.Fatalf("second RetryRejectedHandoffLaunch = (%v, %v), want (true, nil)", handled, err)
	}
	handoff = repo.handoffs[sess.ID]
	if handoff.State != domain.HandoffStateAbandoned || repo.abandonedCause[77] != domain.HandoffAbandonLaunchRefused {
		t.Fatalf("after exhaustion: state=%q cause=%q, want abandoned/launch_refused", handoff.State, repo.abandonedCause[77])
	}
	params = readHandoffParameters(handoff.Parameters)
	if !slices.Equal(params.TriedTools, []string{"claude-code", "codex"}) {
		t.Fatalf("abandoned tried_tools = %v, want [claude-code codex]", params.TriedTools)
	}
}

func TestRetryRejectedHibernateWakePreservesHibernatedAndRecordsRefusal(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newFallbackTestEnv(t, now)
	repo.installations[1].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app","to_approve":true}],"models":[{"id":"gpt-5.4","default":true,"account":"openai"}]}`)
	actionID := int64(600)
	spawnParams, _ := json.Marshal(apiv3.SpawnParameters{Tool: "claude-code"})
	repo.createdActions = append(repo.createdActions, domain.Action{
		ID:         actionID,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateRejected,
		Parameters: spawnParams,
	})
	hpJSON, _ := json.Marshal(handoffParameters{
		Tool:     "claude-code",
		Level:    "standard",
		Choice:   domain.ChoiceOdea,
		ThreadID: 401,
	})
	repo.handoffs[sess.ID] = domain.Handoff{
		ID:          88,
		SessionID:   sess.ID,
		AgentID:     sess.AgentID,
		State:       domain.HandoffStateLaunch,
		TriggerKind: domain.HandoffTriggerHibernate,
		ActionID:    &actionID,
		HandoffNote: "Precious hibernation note.",
		Parameters:  hpJSON,
	}

	handled, err := svc.RetryRejectedHandoffLaunch(context.Background(), 88, actionID, "repository_needs_approval", "project not approved")
	if err != nil || !handled {
		t.Fatalf("RetryRejectedHandoffLaunch(hibernate) = (%v, %v), want (true, nil)", handled, err)
	}
	handoff := repo.handoffs[sess.ID]
	if handoff.State != domain.HandoffStateHibernated {
		t.Fatalf("hibernate state = %q, want hibernated (Axiom 7)", handoff.State)
	}
	if handoff.HandoffNote != "Precious hibernation note." {
		t.Fatalf("handoff_note lost: %q", handoff.HandoffNote)
	}
	if handoff.ActionID != nil {
		t.Fatalf("action_id = %v, want nil", handoff.ActionID)
	}
	if len(repo.refusals) != 1 {
		t.Fatalf("recorded refusals = %d, want 1", len(repo.refusals))
	}
	ref := repo.refusals[0]
	if ref.Kind != domain.LaunchRefusalKindHibernateWake || ref.Repo != "app" || ref.ReasonCode != "repository_needs_approval" {
		t.Fatalf("unexpected refusal: %+v", ref)
	}
	if !slices.Contains(ref.TriedTools, "claude-code") {
		t.Fatalf("refusal tried_tools = %v, want claude-code included", ref.TriedTools)
	}
}

func newDepartBelowMaxWakeEnv(t *testing.T, now time.Time, geminiNeedsApproval bool) (*Service, *fallbackTestRepo, domain.SessionDetail) {
	t.Helper()
	anthID, openaiID, googleID := int64(101), int64(102), int64(103)
	util := 10.0
	resets := now.Add(2 * time.Hour)
	claudeCaps := []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app","to_approve":true}],"models":[{"id":"claude-sonnet-5-5","default":true,"account":"anthropic"}]}`)
	codexCaps := []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"gpt-6.3-astra-max","default":true,"account":"openai"}]}`)
	geminiRepoJSON := `{"name":"app","path":"/srv/app"}`
	if geminiNeedsApproval {
		geminiRepoJSON = `{"name":"app","path":"/srv/app","to_approve":true}`
	}
	geminiCaps := []byte(`{"state":"confirmed","declared":true,"repositories":[` + geminiRepoJSON + `],"models":[{"id":"gemini-4-hydrogen-high","default":true,"account":"google"}]}`)
	orch := &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, MachineName: "workstation", Tool: "claude-code", ToolAccountID: &anthID, Capabilities: claudeCaps},
			{ID: 2, MachineID: 10, MachineName: "workstation", Tool: "codex", ToolAccountID: &openaiID, Capabilities: codexCaps},
			{ID: 3, MachineID: 10, MachineName: "workstation", Tool: "gemini", ToolAccountID: &googleID, Capabilities: geminiCaps},
		},
		choices: []domain.InventoryChoice{
			{Kind: string(domain.ChoiceKindRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTrustedRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "claude-code", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "codex", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "gemini", State: domain.ChoiceStateConfirmed},
		},
		toolAccounts: []domain.ToolAccount{
			{ID: anthID, OwnerUserID: 7, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: openaiID, OwnerUserID: 7, Provider: "openai", Label: "Codex", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: googleID, OwnerUserID: 7, Provider: "google", Label: "Gemini", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		},
		quotas: []domain.QuotaWindow{
			{ToolAccountID: anthID, WindowName: "5h", Scope: "", Utilization: &util, MeasuredAt: now, ResetsAt: &resets},
			{ToolAccountID: openaiID, WindowName: "5h", Scope: "", Utilization: &util, MeasuredAt: now, ResetsAt: &resets},
			{ToolAccountID: googleID, WindowName: "5h", Scope: "", Utilization: &util, MeasuredAt: now, ResetsAt: &resets},
		},
		handoffs: make(map[int64]domain.Handoff),
	}
	base := &levelChainRepo{
		lot1aOrchRepo: orch,
		model:         "claude-sonnet-5-5",
		reasoning:     "medium",
	}
	repo := newFallbackTestRepo(base)
	sess := domain.SessionDetail{
		Session:     domain.Session{ID: 50, AgentID: 5, Code: "ab12c", Adapter: "claude-code", CWD: "/srv/app", LastSeenAt: now},
		AgentName:   "claude",
		AgentType:   "claude-code",
		Repo:        "app",
		MachineID:   10,
		MachineName: "workstation",
		OwnerUserID: 7,
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"workstation": {ID: 10, OwnerUserID: 7, Name: "workstation"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{sess.ID: sess}}
	stores := lot1aStores(orch)
	stores.HandoffInventory = repo.levelChainRepo
	stores.Actions = repo
	stores.Handoffs = repo
	stores.WarmHibernate = repo
	stores.Sleeping = repo
	stores.LaunchFallback = repo
	stores.LaunchRefusals = repo
	stores.accounts.LevelOverrides = repo
	stores.accounts.Levels = repo
	stores.accounts.Actions = repo
	stores.launches.Actions = repo
	svc := newTestService(stubTxManager{}, stores, machines, sessions, &recordingEventBus{}, &stubClock{now: now})
	return svc, repo, sess
}

func TestWakeSetupDepartBelowMaxFallsBackToApprovedNonMaxTool(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, _, sess := newDepartBelowMaxWakeEnv(t, now, false)

	claimed := domain.Handoff{
		ID:            91,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerHibernate,
		RequesterKind: domain.RequesterKindAgent,
		Reason:        "hibernate wake",
	}
	params := handoffParameters{
		Tool:          "claude-code",
		Model:         "claude-sonnet-5-5",
		Reasoning:     "medium",
		Level:         "max",
		Choice:        domain.ChoiceOdea,
		LevelFallback: &domain.LevelFallback{Requested: "max", Obtained: "standard"},
	}
	prep, err := svc.wakeSetup(context.Background(), sess, claimed, params)
	if err != nil {
		t.Fatalf("wakeSetup failed: %v", err)
	}
	if prep.Tool != "gemini" {
		t.Fatalf("prep.Tool = %q, want gemini (approved non-max fallback)", prep.Tool)
	}
	if !slices.Equal(prep.TriedTools, []string{"claude-code"}) {
		t.Fatalf("prep.TriedTools = %v, want [claude-code]", prep.TriedTools)
	}
	if prep.LevelFallback != nil {
		t.Fatalf("prep.LevelFallback = %+v, want nil when lowered by departBelowMax", prep.LevelFallback)
	}
}

func TestWakeSetupDepartBelowMaxRefusesWhenNoApprovedNonMaxToolRemains(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, _, sess := newDepartBelowMaxWakeEnv(t, now, true)

	claimed := domain.Handoff{
		ID:            92,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerHibernate,
		RequesterKind: domain.RequesterKindAgent,
		Reason:        "hibernate wake",
	}
	params := handoffParameters{
		Tool:      "claude-code",
		Model:     "claude-sonnet-5-5",
		Reasoning: "medium",
		Level:     "max",
		Choice:    domain.ChoiceOdea,
	}
	_, err := svc.wakeSetup(context.Background(), sess, claimed, params)
	if err == nil {
		t.Fatal("expected wakeSetup refusal when no approved non-max tool remains")
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeRepositoryNeedsApproval {
		t.Fatalf("err = %v, want refusal %s", err, apiv3.CodeRepositoryNeedsApproval)
	}
}

func TestRetryRejectedHandoffLaunchUsesLockedClaimedParameters(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newFallbackTestEnv(t, now)
	repo.choices = append(repo.choices, domain.InventoryChoice{
		Kind: string(domain.ChoiceKindRepository), Key: "/srv/app", State: domain.ChoiceStateConfirmed,
	})
	actionID := int64(700)
	spawnParams, _ := json.Marshal(apiv3.SpawnParameters{Tool: "claude-code"})
	repo.createdActions = append(repo.createdActions, domain.Action{
		ID:         actionID,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateRejected,
		Parameters: spawnParams,
	})
	staleHP, _ := json.Marshal(handoffParameters{
		Tool:   "claude-code",
		Level:  "standard",
		Choice: domain.ChoiceOdea,
	})
	lockedHP, _ := json.Marshal(handoffParameters{
		Tool:       "claude-code",
		Level:      "standard",
		Choice:     domain.ChoiceOdea,
		TriedTools: []string{"codex"},
	})
	repo.handoffs[sess.ID] = domain.Handoff{
		ID:          93,
		SessionID:   sess.ID,
		AgentID:     sess.AgentID,
		State:       domain.HandoffStateLaunch,
		TriggerKind: domain.HandoffTriggerAuto,
		ActionID:    &actionID,
		HandoffNote: "Continue work.",
		Parameters:  staleHP,
	}
	locked := repo.handoffs[sess.ID]
	locked.Parameters = lockedHP
	repo.lockedOverride = &locked

	handled, err := svc.RetryRejectedHandoffLaunch(context.Background(), 93, actionID, "launch_refused", "host refused")
	if err != nil || !handled {
		t.Fatalf("RetryRejectedHandoffLaunch = (%v, %v), want (true, nil)", handled, err)
	}
	handoff := repo.handoffs[sess.ID]
	if handoff.State != domain.HandoffStateAbandoned {
		t.Fatalf("state = %q, want abandoned (locked tried_tools already included codex)", handoff.State)
	}
	params := readHandoffParameters(handoff.Parameters)
	if !slices.Equal(params.TriedTools, []string{"codex", "claude-code"}) {
		t.Fatalf("tried_tools = %v, want [codex claude-code]", params.TriedTools)
	}
}
