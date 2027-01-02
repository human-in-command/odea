package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type errInjectingFallbackRepo struct {
	*fallbackTestRepo
	listInstErr error
}

func (r *errInjectingFallbackRepo) ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error) {
	if r.listInstErr != nil {
		return nil, r.listInstErr
	}
	return r.fallbackTestRepo.ListInstallationsByMachine(ctx, machineID)
}

func TestWakeSetupDepartBelowMaxEnforcesSetupConsentRefusal(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)

	t.Run("untested major version on lowered kept tool is refused", func(t *testing.T) {
		t.Parallel()
		svc, repo, sess := newDepartBelowMaxWakeEnv(t, now, true)
		repo.installations[0].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"claude-sonnet-5-5","default":true,"account":"anthropic"}]}`)
		repo.installations[0].UntestedMajor = true

		claimed := domain.Handoff{
			ID:            101,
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
			t.Fatal("expected refusal when lowered tool awaits major confirmation")
		}
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion {
			t.Fatalf("err = %v, want refusal %s", err, apiv3.CodeUntestedMajorVersion)
		}
	})

	t.Run("consent required on lowered kept tool is refused", func(t *testing.T) {
		t.Parallel()
		svc, repo, sess := newDepartBelowMaxWakeEnv(t, now, true)
		repo.installations[0].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"claude-sonnet-5-5","default":true,"account":"anthropic"}]}`)
		repo.installations[0].LaunchConsent = &apiv3.LaunchConsent{
			Kind:  apiv3.LaunchConsentUnpromptedActions,
			State: apiv3.LaunchConsentRequired,
		}

		claimed := domain.Handoff{
			ID:            102,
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
			t.Fatal("expected refusal when lowered tool awaits consent")
		}
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeToolConsentRequired {
			t.Fatalf("err = %v, want refusal %s", err, apiv3.CodeToolConsentRequired)
		}
	})
}

func TestVerifyDepositToolOrFallbackEnforcesDepartBelowMax(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, _, sess := newDepartBelowMaxWakeEnv(t, now, false)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: sess.ID, AgentID: sess.AgentID}

	handoff := domain.Handoff{
		ID:            103,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateNote,
		TriggerKind:   domain.HandoffTriggerAuto,
		RequesterKind: domain.RequesterKindAgent,
		Reason:        "auto relay",
	}
	handoffParams := handoffParameters{
		Tool:      "claude-code",
		Model:     "claude-sonnet-5-5",
		Reasoning: "medium",
		Level:     "max",
		Choice:    domain.ChoiceOdea,
	}
	prep := preparedHandoff{
		Tool:         "claude-code",
		Model:        "claude-sonnet-5-5",
		Reasoning:    "medium",
		Level:        "max",
		LaunchChoice: domain.ChoiceOdea,
	}

	if err := svc.verifyDepositToolOrFallback(context.Background(), actor, sess, handoff, handoffParams, &prep); err != nil {
		t.Fatalf("verifyDepositToolOrFallback failed: %v", err)
	}
	if prep.Tool != "gemini" {
		t.Fatalf("prep.Tool = %q, want gemini (lowered below max, not codex max)", prep.Tool)
	}
	if domain.RunsAtMax(prep.Tool, prep.Model, prep.Reasoning, nil, nil) {
		t.Fatalf("fallback candidate %s/%s must be lowered below max", prep.Tool, prep.Model)
	}
}

func TestRetryRejectedHandoffFallbackEnforcesDepartBelowMaxAndSettlesPromptCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newDepartBelowMaxWakeEnv(t, now, false)
	actionID := int64(801)
	spawnParams, _ := json.Marshal(apiv3.SpawnParameters{
		Tool:              "claude-code",
		PromptCacheTTL:    "1h",
		PromptCacheOrigin: apiv3.PromptCacheOriginSubscription,
	})
	repo.createdActions = append(repo.createdActions, domain.Action{
		ID:         actionID,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateRejected,
		Parameters: spawnParams,
	})
	handoffParamsJSON, _ := json.Marshal(handoffParameters{
		Tool:              "claude-code",
		Model:             "claude-sonnet-5-5",
		Reasoning:         "medium",
		Level:             "max",
		Choice:            domain.ChoiceOdea,
		PromptCacheTTL:    "1h",
		PromptCacheOrigin: apiv3.PromptCacheOriginSubscription,
	})
	repo.handoffs[sess.ID] = domain.Handoff{
		ID:            104,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerAuto,
		RequesterKind: domain.RequesterKindAgent,
		ActionID:      &actionID,
		HandoffNote:   "Continue carefully.",
		Parameters:    handoffParamsJSON,
	}

	handled, err := svc.RetryRejectedHandoffLaunch(context.Background(), 104, actionID, "repository_needs_approval", "host rejected claude")
	if err != nil || !handled {
		t.Fatalf("RetryRejectedHandoffLaunch = (%v, %v), want (true, nil)", handled, err)
	}
	updated := repo.handoffs[sess.ID]
	if updated.State != domain.HandoffStateLaunch {
		t.Fatalf("state = %q, want launch", updated.State)
	}
	updatedParams := readHandoffParameters(updated.Parameters)
	if updatedParams.Tool != "gemini" {
		t.Fatalf("repointed tool = %q, want gemini (lowered below max)", updatedParams.Tool)
	}
	if domain.RunsAtMax(updatedParams.Tool, updatedParams.Model, updatedParams.Reasoning, nil, nil) {
		t.Fatalf("repointed model %s/%s must be below max", updatedParams.Tool, updatedParams.Model)
	}
	if updatedParams.PromptCacheTTL != "" || updatedParams.PromptCacheOrigin != "" {
		t.Fatalf("repointed prompt cache = (%q, %q), want cleared for gemini", updatedParams.PromptCacheTTL, updatedParams.PromptCacheOrigin)
	}
	lastAct := repo.createdActions[len(repo.createdActions)-1]
	retrySpawn, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](lastAct.Parameters)
	if retrySpawn.PromptCacheTTL != "" || retrySpawn.PromptCacheOrigin != "" {
		t.Fatalf("spawn action prompt cache = (%q, %q), want cleared for gemini", retrySpawn.PromptCacheTTL, retrySpawn.PromptCacheOrigin)
	}
}

func TestRetryRejectedHandoffLaunchPropagatesErrUnavailableWithoutAbandonOrRefusal(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)

	for _, trigger := range []string{domain.HandoffTriggerAuto, domain.HandoffTriggerHibernate} {
		t.Run(trigger, func(t *testing.T) {
			t.Parallel()
			svc, baseRepo, sess := newFallbackTestEnv(t, now)
			injected := &errInjectingFallbackRepo{
				fallbackTestRepo: baseRepo,
				listInstErr:      errors.New("temporary database outage"),
			}
			svc.stores.Installations = injected

			actionID := int64(900)
			spawnParams, _ := json.Marshal(apiv3.SpawnParameters{Tool: "claude-code"})
			baseRepo.createdActions = append(baseRepo.createdActions, domain.Action{
				ID:         actionID,
				Type:       domain.ActionTypeSessionSpawn,
				State:      domain.ActionStateRejected,
				Parameters: spawnParams,
			})
			paramsJSON, _ := json.Marshal(handoffParameters{
				Tool:   "claude-code",
				Level:  "standard",
				Choice: domain.ChoiceOdea,
			})
			baseRepo.handoffs[sess.ID] = domain.Handoff{
				ID:          105,
				SessionID:   sess.ID,
				AgentID:     sess.AgentID,
				State:       domain.HandoffStateLaunch,
				TriggerKind: trigger,
				ActionID:    &actionID,
				HandoffNote: "Keep this note safe.",
				Parameters:  paramsJSON,
			}

			handled, err := svc.RetryRejectedHandoffLaunch(context.Background(), 105, actionID, "launch_refused", "rejected")
			if !errors.Is(err, domain.ErrUnavailable) || handled {
				t.Fatalf("RetryRejectedHandoffLaunch = (%v, %v), want (false, ErrUnavailable)", handled, err)
			}
			after := baseRepo.handoffs[sess.ID]
			if after.State != domain.HandoffStateLaunch {
				t.Fatalf("handoff state mutated to %q on ErrUnavailable, want launch preserved", after.State)
			}
			if len(baseRepo.refusals) != 0 {
				t.Fatalf("recorded %d launch refusals on ErrUnavailable, want 0", len(baseRepo.refusals))
			}
		})
	}
}

func TestWakeSetupFallbackToolUsesFallbackActiveMajorAndNotPredecessorMajor(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newFallbackTestEnv(t, now)
	sess.ToolVersionMajor = "1"
	repo.installations[0].VersionMajor = "1"
	repo.installations[1].VersionMajor = "2"

	claimed := domain.Handoff{
		ID:            106,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerHibernate,
		RequesterKind: domain.RequesterKindAgent,
		HandoffNote:   "Carry on with fallback tool.",
		Reason:        "hibernate wake",
	}
	params := handoffParameters{
		Tool:      "claude-code",
		Model:     "claude-sonnet-4-6",
		Reasoning: "medium",
		Level:     "standard",
		Choice:    domain.ChoiceOdea,
	}

	prep, err := svc.wakeSetup(context.Background(), sess, claimed, params)
	if err != nil {
		t.Fatalf("wakeSetup fallback failed: %v", err)
	}
	if prep.Tool != "codex" {
		t.Fatalf("prep.Tool = %q, want codex (approved fallback)", prep.Tool)
	}
	if prep.TargetMajor != "2" {
		t.Fatalf("prep.TargetMajor = %q, want fallback active major 2 (not predecessor major 1)", prep.TargetMajor)
	}
}

func TestWakeSetupSameToolPinnedTestedMajorSurvivesUntestedActiveMajor(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newFallbackTestEnv(t, now)
	sess.ToolVersionMajor = "1"
	repo.installations[0].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"claude-sonnet-4-6","default":true,"account":"anthropic"}]}`)
	repo.installations[0].Version = "2.0.0"
	repo.installations[0].VersionMajor = "2"
	repo.installations[0].UntestedMajor = true
	repo.installations[0].InstalledMajors = []domain.InstalledToolMajor{
		{Major: "1", Version: "1.9.0", UntestedMajor: false},
		{Major: "2", Version: "2.0.0", UntestedMajor: true, IsDefault: true},
	}

	claimed := domain.Handoff{
		ID:            107,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerHibernate,
		RequesterKind: domain.RequesterKindAgent,
		HandoffNote:   "Resume on pinned major 1.",
		Reason:        "hibernate wake",
	}
	params := handoffParameters{
		Tool:      "claude-code",
		Model:     "claude-sonnet-4-6",
		Reasoning: "medium",
		Level:     "standard",
		Choice:    domain.ChoiceOdea,
	}

	prep, err := svc.wakeSetup(context.Background(), sess, claimed, params)
	if err != nil {
		t.Fatalf("wakeSetup on pinned tested major 1 failed: %v", err)
	}
	if prep.Tool != "claude-code" || prep.TargetMajor != "1" {
		t.Fatalf("prep = (tool=%q, target_major=%q), want (claude-code, 1)", prep.Tool, prep.TargetMajor)
	}
}

func TestWakeSetupDepartBelowMaxMajorRefusalMarksKeptToolTriedNotCandidate(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	svc, repo, sess := newDepartBelowMaxWakeEnv(t, now, true)
	sess.ToolVersionMajor = "2"
	repo.installations = repo.installations[:2]
	repo.installations[0].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"claude-sonnet-5-5","default":true,"account":"anthropic"}]}`)
	repo.installations[0].Version = "2.0.0"
	repo.installations[0].VersionMajor = "2"
	repo.installations[0].UntestedMajor = true
	repo.installations[0].InstalledMajors = []domain.InstalledToolMajor{
		{Major: "1", Version: "1.9.0", UntestedMajor: false},
		{Major: "2", Version: "2.0.0", UntestedMajor: true, IsDefault: true},
	}
	repo.installations[1].Capabilities = []byte(`{"state":"confirmed","declared":true,"repositories":[{"name":"app","path":"/srv/app"}],"models":[{"id":"gpt-6.3-astra-max","account":"openai"},{"id":"gpt-6.1-terra","default":true,"account":"openai"}]}`)
	repo.installations[1].Version = "1.5.0"
	repo.installations[1].VersionMajor = "1"

	claimed := domain.Handoff{
		ID:            108,
		SessionID:     sess.ID,
		AgentID:       sess.AgentID,
		State:         domain.HandoffStateLaunch,
		TriggerKind:   domain.HandoffTriggerHibernate,
		RequesterKind: domain.RequesterKindAgent,
		HandoffNote:   "Keep going on healthy tool below max.",
		Reason:        "hibernate wake",
	}
	params := handoffParameters{
		Tool:      "claude-code",
		Model:     "claude-sonnet-5-5",
		Reasoning: "medium",
		Level:     "max",
		Choice:    domain.ChoiceOdea,
	}

	prep, err := svc.wakeSetup(context.Background(), sess, claimed, params)
	if err != nil {
		t.Fatalf("wakeSetup failed: %v", err)
	}
	if prep.Tool != "codex" {
		t.Fatalf("prep.Tool = %q, want codex (healthy fallback lowered below max)", prep.Tool)
	}
	if domain.RunsAtMax(prep.Tool, prep.Model, prep.Reasoning, nil, nil) {
		t.Fatalf("prep %s/%s must be below max", prep.Tool, prep.Model)
	}
	if prep.TargetMajor != "1" {
		t.Fatalf("prep.TargetMajor = %q, want 1", prep.TargetMajor)
	}
	if len(prep.TriedTools) != 1 || prep.TriedTools[0] != "claude-code" {
		t.Fatalf("prep.TriedTools = %v, want [claude-code]", prep.TriedTools)
	}
}
