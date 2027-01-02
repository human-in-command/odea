package handoff

import (
	"context"
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestHandoffNeverConfirmsAMajorThatAppearedAfterTheRequest(t *testing.T) {
	for _, kind := range []domain.ActorKind{domain.ActorOperator, domain.ActorSession} {
		svc, repo := consentHandoffEnv("")
		repo.installations[0].UntestedMajor = true
		err := depositNote(svc, kind)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion || !strings.Contains(ref.WhatToDo, "stores nothing") {
			t.Fatalf("%s: err = %v", kind, err)
		}
		if note := repo.handoffs[501]; len(repo.createdActions) != 0 || note.State != domain.HandoffStateNote || note.HandoffNote != "" {
			t.Errorf("%s: a refused deposit wrote: %+v %+v", kind, repo.createdActions, note)
		}
	}

	svc, repo := consentHandoffEnv("")
	repo.installations[0].UntestedMajor = true
	rescued, err := svc.RescueExpiredHandoff(context.Background(), 7)
	var ref *domain.Refusal
	if rescued || !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion || len(repo.createdActions) != 0 {
		t.Fatalf("rescued=%v err=%v actions=%d", rescued, err, len(repo.createdActions))
	}
}

func TestHibernationWakeUsesSessionMajorEvenWhenActiveMajorSwitched(t *testing.T) {
	svc, repo := consentHandoffEnv("")
	tool := repo.installations[0].Tool
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, Adapter: tool},
		AgentType: tool, MachineID: 10, MachineName: "workstation", OwnerUserID: 1,
		ToolVersionMajor: "1",
	}

	repo.installations[0].Version = "2.7.0"
	repo.installations[0].VersionMajor = "2"
	repo.installations[0].UntestedMajor = true
	repo.installations[0].InstalledMajors = []domain.InstalledToolMajor{
		{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
		{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
	}

	quad, targetMajor, err := svc.prepareHandoffQuadruplet(
		context.Background(),
		RequestHandoffInput{ActorKind: domain.ActorOperator, HibernationWake: true, HasHandoffNote: true},
		sess, "", "", tool, "", "", nil,
		handoffProject{machine: repo.installations, accounts: repo.toolAccounts},
	)
	if err != nil || quad.Refusal != nil || targetMajor != "1" {
		t.Fatalf("expected same-major wake on 1, got targetMajor=%q refusal=%+v err=%v", targetMajor, quad.Refusal, err)
	}
}

func TestHibernationWakeChecksConfirmationOnSessionMajor(t *testing.T) {
	svc, repo := consentHandoffEnv("")
	tool := repo.installations[0].Tool
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, Adapter: tool},
		AgentType: tool, MachineID: 10, MachineName: "workstation", OwnerUserID: 1,
		ToolVersionMajor: "2",
	}

	repo.installations[0].Version = "1.19.6"
	repo.installations[0].VersionMajor = "1"
	repo.installations[0].UntestedMajor = false
	repo.installations[0].InstalledMajors = []domain.InstalledToolMajor{
		{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
		{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
	}

	quad, _, err := svc.prepareHandoffQuadruplet(
		context.Background(),
		RequestHandoffInput{ActorKind: domain.ActorOperator, HibernationWake: true, HasHandoffNote: true},
		sess, "", "", tool, "", "", nil,
		handoffProject{machine: repo.installations, accounts: repo.toolAccounts},
	)
	if err != nil || quad.Refusal == nil || quad.Refusal.Code != apiv3.CodeUntestedMajorVersion {
		t.Fatalf("expected untested_major_version refusal on session major 2, got refusal=%+v err=%v", quad.Refusal, err)
	}
}

func TestDepartBelowMaxDuringHibernationWakeEnforcesSessionMajor(t *testing.T) {
	setupEnv := func(sessMajor string, activeUntested bool) (*Service, domain.SessionDetail, domain.Handoff, *preparedHandoff) {
		svc, repo := consentHandoffEnv("")
		tool := repo.installations[0].Tool
		stores := svc.stores
		stores.HandoffInventory = &effortLevelRepo{lot1aOrchRepo: repo.lot1aOrchRepo, model: "claude-sonnet-5-5"}
		svc.stores = stores
		repo.levelChoices = []domain.LevelModelChoice{
			{Tool: tool, Provider: "anthropic", LevelRank: domain.MaxRank, ModelID: "claude-opus-5-5"},
			{Tool: tool, Provider: "anthropic", LevelRank: domain.StandardRank, ModelID: "claude-sonnet-5-5"},
		}
		repo.installations[0].Capabilities = []byte(`{"models":["claude-sonnet-5-5","claude-opus-5-5"]}`)
		if activeUntested {
			repo.installations[0].Version = "2.7.0"
			repo.installations[0].VersionMajor = "2"
			repo.installations[0].UntestedMajor = true
		} else {
			repo.installations[0].Version = "1.19.6"
			repo.installations[0].VersionMajor = "1"
			repo.installations[0].UntestedMajor = false
		}
		repo.installations[0].InstalledMajors = []domain.InstalledToolMajor{
			{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
			{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
		}
		sess := domain.SessionDetail{
			Session:          domain.Session{ID: 501, Adapter: tool},
			AgentType:        tool,
			MachineID:        10,
			MachineName:      "workstation",
			OwnerUserID:      1,
			ToolVersionMajor: sessMajor,
		}
		claimed := domain.Handoff{
			ID:            7,
			SessionID:     501,
			RequesterKind: domain.RequesterKindAgent,
			Reason:        "hibernation",
			TriggerKind:   "auto",
			HandoffNote:   "resume note",
		}
		prep := &preparedHandoff{
			Tool:         tool,
			Model:        "claude-opus-5-5",
			CurrentTool:  tool,
			CurrentModel: "claude-sonnet-5-5",
			Project:      handoffProject{machine: repo.installations, accounts: repo.toolAccounts},
		}
		return svc, sess, claimed, prep
	}

	t.Run("keeps session major 1 when active major switched to unconfirmed 2", func(t *testing.T) {
		svc, sess, claimed, prep := setupEnv("1", true)
		lowered, err := svc.departBelowMax(context.Background(), sess, claimed, handoffParameters{}, true, prep, nil)
		if err != nil || !lowered {
			t.Fatalf("departBelowMax: lowered=%v err=%v", lowered, err)
		}
		if prep.TargetMajor != "1" {
			t.Fatalf("targetMajor=%q, want 1", prep.TargetMajor)
		}
		if err := svc.verifyWakeMajor(context.Background(), sess, true, prep); err != nil {
			t.Fatalf("verifyWakeMajor: %v", err)
		}
	})

	t.Run("stops with 409 untested_major_version instead of falling back to kept setup", func(t *testing.T) {
		svc, sess, claimed, prep := setupEnv("2", false)
		lowered, err := svc.departBelowMax(context.Background(), sess, claimed, handoffParameters{}, true, prep, nil)
		var ref *domain.Refusal
		if lowered || !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion {
			t.Fatalf("departBelowMax: lowered=%v err=%v, want 409 untested_major_version", lowered, err)
		}
	})
}
