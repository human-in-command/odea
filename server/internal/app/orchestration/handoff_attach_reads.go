package orchestration

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
)

func (s *Service) resolveAttachHandoff(txCtx context.Context, act domain.Action, paramHandoffID int64) (domain.Handoff, bool, error) {
	if paramHandoffID > 0 {
		found, err := s.stores.HandoffCore.GetHandoffByID(txCtx, paramHandoffID)
		if err == nil {
			return found, true, nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.Handoff{}, false, err
		}
	}
	found, err := s.stores.HandoffCore.GetHandoffByActionID(txCtx, act.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Handoff{}, false, nil
	}
	if err != nil {
		return domain.Handoff{}, false, err
	}
	return found, true, nil
}

func (s *Service) attachPredecessor(txCtx context.Context, handoff domain.Handoff) (domain.SessionDetail, bool, string, error) {
	predLabel := fmt.Sprintf("session #%d", handoff.SessionID)
	if s.sessions == nil {
		return domain.SessionDetail{}, false, predLabel, nil
	}
	old, err := s.sessions.GetSessionByID(txCtx, handoff.SessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.SessionDetail{}, false, predLabel, nil
	}
	if err != nil {
		return domain.SessionDetail{}, false, predLabel, err
	}
	return old, true, fmt.Sprintf("%s#%s", old.Handle(), old.Code), nil
}
