package shared

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type stoppingRule struct {
	GestureRule
	stopped []*domain.StoppedGesture
}

func (rule *stoppingRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, kept domain.KeptGesture) error {
	rule.stopped = append(rule.stopped, stopped)
	if kept.Call != "" {
		return errors.New("an agreement was asked")
	}
	return stopped.WithoutAgreement()
}

func TestAStoppedGestureOutsideTheCommandsIsRecordedWithoutAnAgreement(t *testing.T) {
	rule := &stoppingRule{}
	needed := &domain.StoppedGesture{
		Refusal: domain.Conflict(apiv3.CodeStructureAgreement, "Not foreseen.", "Wait."),
		Needed:  &domain.NeededAgreement{Why: "Not foreseen.", Approver: domain.CrewMember{Party: domain.PlanPartyOwner}},
	}
	var refusal *domain.Refusal
	if err := TraceStoppedGesture(t.Context(), rule, needed); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses || len(rule.stopped) != 1 {
		t.Errorf("a stopped gesture gives %v, %d recorded", err, len(rule.stopped))
	}
	other := errors.New("the thread is closed")
	if err := TraceStoppedGesture(t.Context(), rule, other); !errors.Is(err, other) || len(rule.stopped) != 1 {
		t.Errorf("another failure gives %v, %d recorded", err, len(rule.stopped))
	}
	if err := TraceStoppedGesture(t.Context(), rule, nil); err != nil {
		t.Errorf("a gesture that was made gives %v", err)
	}
}
