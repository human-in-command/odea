package ui

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
)

// Only the signed-in human gives a consent: every other credential is refused
// before anything is read, so the service needs no store here.
func TestGiveLaunchConsentRefusesEveryNonHumanCredential(t *testing.T) {
	svc := NewService(Stores{}, nil, "test")
	for name, actor := range map[string]domain.Actor{
		"agent session": {Kind: domain.ActorSession, UserID: 1, AgentID: 2, SessionID: 3, MachineID: 4},
		"machine token": {Kind: domain.ActorMachine, UserID: 1, MachineID: 4},
		"gateway agent": {Kind: domain.ActorGateway, GatewayID: 1, AgentID: 2},
	} {
		_, err := svc.GiveLaunchConsent(context.Background(), actor, 4, "claude-code")
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: err = %v, want forbidden", name, err)
		}
	}
	if _, err := svc.GiveLaunchConsent(context.Background(), domain.Actor{}, 4, "claude-code"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("anonymous: err = %v, want unauthorized", err)
	}
}
