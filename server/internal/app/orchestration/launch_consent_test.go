package orchestration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const consentRequiredCaps = `{"launch_consent":{"kind":"unprompted_actions","state":"required"},"models":["claude-sonnet-5-5-medium"]}`

func TestAvailableInstallationsLeaveOutAToolAwaitingConsent(t *testing.T) {
	insts := []domain.Installation{
		{Tool: "claude-code", Capabilities: []byte(consentRequiredCaps)},
		{Tool: "codex", Capabilities: []byte(`{"launch_consent":{"kind":"unprompted_actions","state":"given"}}`)},
	}
	declared, available, _ := filterAvailableInstallations(insts, nil)
	if len(declared) != 2 || len(available) != 1 || available[0].Tool != "codex" {
		t.Fatalf("declared=%d available=%v, want only codex", len(declared), available)
	}
}

func TestLaunchRefusesAToolAwaitingConsentBeforeAnyAction(t *testing.T) {
	cases := []struct {
		name  string
		actor domain.Actor
		in    LaunchSessionInput
		want  error
	}{
		{"named by the human", domain.Actor{Kind: domain.ActorOperator, UserID: 1},
			LaunchSessionInput{Machine: "workstation", Tool: "claude-code", Level: "standard", Role: "w"}, domain.ErrConflict},
		{"named by an agent", domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 5, AgentID: 3, MachineName: "workstation"},
			LaunchSessionInput{Machine: "workstation", Tool: "claude-code", Level: "standard", Role: "w", Because: "test"}, domain.ErrForbidden},
		{"no tool named and no other", domain.Actor{Kind: domain.ActorOperator, UserID: 1},
			LaunchSessionInput{Machine: "workstation", Role: "w"}, domain.ErrConflict},
	}
	for _, tc := range cases {
		insts := []domain.Installation{{ID: 1, MachineID: 10, Tool: "claude-code", Capabilities: []byte(consentRequiredCaps)}}
		svc, repo, _ := newSpawnCatalogTestEnv(insts, nil, nil)
		_, err := svc.LaunchSession(context.Background(), tc.actor, tc.in)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeToolConsentRequired || !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %s %v", tc.name, err, apiv3.CodeToolConsentRequired, tc.want)
		}
		if len(repo.actions) != 0 {
			t.Errorf("%s: %d action(s) created by a refused launch", tc.name, len(repo.actions))
		}
	}
}

// A successor runs by the same rule as a spawn, inherited tool included.
func TestHandoffRefusesAToolAwaitingConsent(t *testing.T) {
	insts := []domain.Installation{{ID: 1, MachineID: 10, Tool: "claude-code", Capabilities: []byte(consentRequiredCaps)}}
	svc, _, _ := newSpawnCatalogTestEnv(insts, nil, nil)
	sess := domain.SessionDetail{MachineID: 10, MachineName: "workstation", OwnerUserID: 1}
	// An agent reads that only the owner can give the consent.
	for kind, want := range map[domain.ActorKind]error{domain.ActorOperator: domain.ErrConflict, domain.ActorSession: domain.ErrForbidden} {
		quad, err := svc.prepareHandoffQuadruplet(context.Background(), kind, sess, "", "", "claude-code", "", "", nil, handoffProject{})
		if err != nil {
			t.Fatal(err)
		}
		if quad.Refusal == nil || quad.Refusal.Code != apiv3.CodeToolConsentRequired || !errors.Is(quad.Refusal, want) {
			t.Fatalf("%s: refusal = %v, want %s %v", kind, quad.Refusal, apiv3.CodeToolConsentRequired, want)
		}
	}
}

// consentHandoffEnv is a session whose handoff waits for its note past the
// deadline, on a tool that declares the given launch consent ("" for none).
func consentHandoffEnv(state string) (*Service, *failingReads) {
	svc, repo := failedReadEnv()
	if state != "" {
		repo.installations[0].Capabilities = []byte(`{"launch_consent":{"kind":"unprompted_actions","state":"` + state + `"},"models":["claude-sonnet-5-5"]}`)
	}
	due := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	repo.handoffs = map[int64]domain.Handoff{501: {
		ID: 7, SessionID: 501, State: domain.HandoffStateNote, TriggerKind: "manual", DueAt: &due,
		Parameters: []byte(`{"tool":"claude-code","model":"claude-sonnet-5-5"}`),
	}}
	stores := svc.stores
	stores.HandoffCore = &handoffByID{lot1aOrchRepo: repo.lot1aOrchRepo}
	svc.stores = stores
	return svc, repo
}

func depositNote(svc *Service, kind domain.ActorKind) error {
	actor := domain.Actor{Kind: kind, UserID: 1}
	if kind == domain.ActorSession {
		actor.SessionID, actor.AgentID, actor.MachineID = 501, 11, 10
	}
	_, _, err := svc.DepositHandoffNote(context.Background(), actor, 501, "continue the work")
	return err
}

// A deposit whose successor waits for the owner's consent is refused with its
// reason and writes nothing (#2087).
func TestHandoffDepositRefusesAToolAwaitingConsent(t *testing.T) {
	cases := map[domain.ActorKind]error{domain.ActorOperator: domain.ErrConflict, domain.ActorSession: domain.ErrForbidden}
	for kind, want := range cases {
		svc, repo := consentHandoffEnv("required")
		err := depositNote(svc, kind)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeToolConsentRequired || !errors.Is(err, want) {
			t.Fatalf("%s: err = %v, want %s %v", kind, err, apiv3.CodeToolConsentRequired, want)
		}
		if !strings.Contains(ref.WhatToDo, "stores nothing") {
			t.Errorf("%s: what_to_do = %q, want it to say that nothing is stored", kind, ref.WhatToDo)
		}
		if h := repo.handoffs[501]; len(repo.createdActions) != 0 || h.State != domain.HandoffStateNote || h.HandoffNote != "" {
			t.Errorf("%s: a refused deposit wrote: %+v %+v", kind, repo.createdActions, h)
		}
	}
}

// At the deadline, the emergency relaunch is refused by the same rule: no
// launch, and a refusal that the sweeper does not retry (#2087).
func TestExpiredHandoffRescueRefusesAToolAwaitingConsent(t *testing.T) {
	svc, repo := consentHandoffEnv("required")
	rescued, err := svc.RescueExpiredHandoff(context.Background(), 7)
	var ref *domain.Refusal
	if rescued || !errors.As(err, &ref) || ref.Code != apiv3.CodeToolConsentRequired || errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("rescued=%v err=%v, want a %s refusal", rescued, err, apiv3.CodeToolConsentRequired)
	}
	if len(repo.createdActions) != 0 || repo.handoffs[501].State != domain.HandoffStateNote {
		t.Fatalf("launched without the consent: %+v %+v", repo.createdActions, repo.handoffs[501])
	}
}

// With the consent given, or none asked, both launch the successor.
func TestHandoffDepositAndRescueLaunchWithoutAnAwaitedConsent(t *testing.T) {
	for _, state := range []string{"given", ""} {
		svc, repo := consentHandoffEnv(state)
		if err := depositNote(svc, domain.ActorSession); err != nil || len(repo.createdActions) != 1 {
			t.Errorf("deposit, consent %q: err=%v actions=%d, want one launch", state, err, len(repo.createdActions))
		}
		svc, repo = consentHandoffEnv(state)
		rescued, err := svc.RescueExpiredHandoff(context.Background(), 7)
		if err != nil || !rescued || len(repo.createdActions) != 1 {
			t.Errorf("rescue, consent %q: rescued=%v err=%v actions=%d, want one launch", state, rescued, err, len(repo.createdActions))
		}
	}
}
