package orchestration

import (
	"context"
	"errors"
	"testing"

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
		quad, err := svc.prepareHandoffQuadruplet(context.Background(), kind, sess, "", "", "claude-code", "", "", handoffProject{})
		if err != nil {
			t.Fatal(err)
		}
		if quad.Refusal == nil || quad.Refusal.Code != apiv3.CodeToolConsentRequired || !errors.Is(quad.Refusal, want) {
			t.Fatalf("%s: refusal = %v, want %s %v", kind, quad.Refusal, apiv3.CodeToolConsentRequired, want)
		}
	}
}
