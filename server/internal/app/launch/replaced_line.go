package launch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) sayReplacedInTx(txCtx context.Context, act domain.Action, successor domain.SessionDetail, threadID int64, now time.Time) (int64, error) {
	if act.ReplacesSessionID == nil {
		return 0, nil
	}
	if _, err := s.stores.Handoffs.SilentlyCancelPendingHandoffNotes(txCtx, *act.ReplacesSessionID, domain.HandoffAbandonOther, domain.ReplacedHandoffReason, now); err != nil {
		return 0, err
	}
	if threadID <= 0 || s.sessions == nil {
		return 0, nil
	}
	old, err := s.sessions.GetSessionByID(txCtx, *act.ReplacesSessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	detail := domain.HandoffDetail{
		Stage:                domain.HandoffLineStageReplaced,
		Predecessor:          fmt.Sprintf("%s#%s", old.Handle(), old.Code),
		PredecessorSessionID: old.ID,
		Successor:            fmt.Sprintf("%s#%s", successor.Handle(), successor.Code),
		SuccessorSessionID:   successor.ID,
	}
	_, data, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return 0, err
	}
	line := domain.HandoffReplacedContent(detail.Successor, detail.Predecessor)
	return s.stores.Actions.PostThreadSystemMessage(txCtx, threadID, line, "invited", data, now)
}

func positiveID(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}
