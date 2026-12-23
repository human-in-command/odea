package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

type consentParamsStore struct {
	uiports.LaunchConsentRepository
	uiports.UILaunchRepository
	uiports.MachineActionsRepository
	written []byte
}

func (s *consentParamsStore) GetOwnedMachine(context.Context, int64, int64) (domain.Machine, error) {
	return domain.Machine{ID: 4, Name: "devbox"}, nil
}

func (s *consentParamsStore) ListConsentAwaitingInstallations(context.Context, int64) ([]uiports.ConsentInstallationRow, error) {
	return []uiports.ConsentInstallationRow{{Installation: domain.Installation{ID: 2, MachineID: 4, Tool: "claude-code"}}}, nil
}

func (s *consentParamsStore) ListLastConsentActions(context.Context, []int64) ([]uiports.ConsentActionRow, error) {
	return nil, nil
}

func (s *consentParamsStore) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return nil, nil
}

func (s *consentParamsStore) CreateConsentAction(_ context.Context, _ int64, _ string, parameters []byte, _ time.Time) (int64, error) {
	s.written = parameters
	return 1, nil
}

// The golden bytes of the consent action's parameters (#1785).
func TestLaunchConsentParamsGolden(t *testing.T) {
	store := &consentParamsStore{}
	svc := NewService(Stores{LaunchConsent: store, Launch: store, MachineActions: store}, nil, "test")
	if _, err := svc.GiveLaunchConsent(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 4, "claude-code"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(store.written), `{"machine_id":4,"tool":"claude-code"}`; got != want {
		t.Errorf("parameters changed:\n got  %s\n want %s", got, want)
	}
}
