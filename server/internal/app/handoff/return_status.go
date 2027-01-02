package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) GetHandoffReturnStatus(ctx context.Context, handoffID int64, delayMin float64) (*domain.HandoffReturnStatus, error) {
	handoff, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if err != nil {
		return nil, err
	}
	retAt, err := s.stores.HandoffReturns.GetHandoffReturnTimestamp(ctx, handoffID)
	if err != nil {
		return nil, err
	}
	return domain.EvaluateHandoffReturn(handoff, retAt, s.clock.Now().UTC(), delayMin), nil
}

// One query for all the done handoffs, not one per handoff (#1435).
func (s *Service) ListHandoffReturnStatuses(ctx context.Context, handoffs []domain.Handoff, delayMin float64) (map[int64]*domain.HandoffReturnStatus, error) {
	ids := make([]int64, 0, len(handoffs))
	for _, handoff := range handoffs {
		if handoff.State == domain.HandoffStateDone {
			ids = append(ids, handoff.ID)
		}
	}
	out := make(map[int64]*domain.HandoffReturnStatus, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	returns, err := s.stores.HandoffReturns.ListHandoffReturnTimestamps(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	for _, handoff := range handoffs {
		if handoff.State != domain.HandoffStateDone {
			continue
		}
		var retAt *time.Time
		if stamp, ok := returns[handoff.ID]; ok {
			retAt = &stamp
		}
		out[handoff.ID] = domain.EvaluateHandoffReturn(handoff, retAt, now, delayMin)
	}
	return out, nil
}

func (s *Service) ListSilentHandoffs(ctx context.Context, ownerUserID int64, delayMin float64) ([]domain.Handoff, error) {
	if delayMin <= 0 {
		delayMin = domain.HandoffDefaultReturnDelayMins
	}
	cutoff := s.clock.Now().UTC().Add(-time.Duration(delayMin * float64(time.Minute)))
	return s.stores.HandoffReturns.ListSilentDoneHandoffsByOwner(ctx, ownerUserID, cutoff)
}

func (s *Service) handoffReturnCooldown(ctx context.Context, sessionID int64, triggerContext, triggerThreshold *int) (domain.HandoffReturnCooldownDecision, error) {
	if s.stores.HandoffReturns == nil {
		return domain.HandoffReturnCooldownDecision{}, nil
	}
	ret, err := s.stores.HandoffReturns.GetSuccessorRecentReturn(ctx, sessionID)
	if err != nil {
		return domain.HandoffReturnCooldownDecision{}, err
	}
	return domain.EvaluateHandoffReturnCooldown(domain.HandoffReturnCooldownInput{
		ReturnedAt:       ret.ReturnedAt,
		DoneAt:           ret.DoneAt,
		MinContextUsed:   ret.MinContextUsed,
		TriggerContext:   triggerContext,
		TriggerThreshold: triggerThreshold,
		Now:              s.clock.Now().UTC(),
	}), nil
}

// The 30-minute AFTER_RETURN cooldown stops handoffs from looping right after a takeover.
func (s *Service) IsHandoffReturnCooldownActive(ctx context.Context, sessionID int64) (bool, error) {
	dec, err := s.handoffReturnCooldown(ctx, sessionID, nil, nil)
	if err != nil {
		return false, err
	}
	return dec.Active, nil
}
