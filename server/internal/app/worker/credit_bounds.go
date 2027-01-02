package worker

import (
	"context"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) seatBounds(ctx context.Context, sess workerports.CreditSession) domain.SeatLevels {
	return shared.LevelBoundsOf(ctx, s.gestures, domain.AskSeatLevels(domain.RecordedActor{Session: sess.SessionID}))
}

func pickWithinSeat(
	levels domain.SeatLevels, rank int, current string, inputs *creditFailoverInputs,
	pick func(rank int) (*domain.Installation, domain.AvailableModel),
) (*domain.Installation, domain.AvailableModel, string) {
	if !levels.IsBounded() {
		inst, model := pick(rank)
		return inst, model, ""
	}
	for _, near := range levels.RanksNear(rank) {
		inst, model := pick(near)
		if inst == nil {
			continue
		}
		got := domain.ResolveSessionLevel(inst.Tool, model.ID, switchReasoning(current, inst.Tool, model), inputs.choices, inputs.overrides)
		if got != "" && levels.Admits(domain.CognitiveLevel(got)) {
			return inst, model, got
		}
	}
	return nil, domain.AvailableModel{}, ""
}

func switchReasoning(current, tool string, target domain.AvailableModel) string {
	if target.Effort != "" {
		return target.Effort
	}
	if kept := strings.TrimSpace(current); kept != "" && domain.ToolAcceptsReasoning(tool, kept) {
		return kept
	}
	return ""
}
