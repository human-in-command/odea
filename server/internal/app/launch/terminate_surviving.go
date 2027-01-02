package launch

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) endSurvivingHandoffSession(
	ctx context.Context,
	sess domain.SessionDetail,
	reason string,
	endReason apiv3.SessionEndReason,
	now time.Time,
	termCtx terminationContext,
) (domain.Action, bool, error) {
	detail := "dead session with surviving handoff: handoff cancelled, closed in Odea only"
	paramsJSON, resultJSON, err := agoraOnlyTerminatePayloads(detail, sess.ID, reason, endReason)
	if err != nil {
		return domain.Action{}, false, err
	}
	sid := sess.ID
	finishedAt := now
	var created domain.Action
	var moved bool
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var abandonErr error
		moved, abandonErr = s.stores.WarmHibernateCancel.AbandonDepositedHandoff(txCtx, sess.ID, domain.HandoffAbandonSessionEnded, reason, now)
		if abandonErr != nil || !moved {
			return abandonErr
		}
		act, txErr := s.stores.Launches.CreateAction(txCtx, domain.Action{
			Type:               domain.ActionTypeSessionTerminate,
			TargetSessionID:    &sid,
			RequesterKind:      termCtx.requesterKind,
			RequesterAgentID:   termCtx.reqAgentID,
			RequesterSessionID: termCtx.reqSessionID,
			RequesterHandle:    termCtx.handle,
			OriginThreadID:     termCtx.originThreadID,
			ParentActionID:     termCtx.parentActionID,
			Depth:              1,
			State:              domain.ActionStateDone,
			Parameters:         paramsJSON,
			Result:             resultJSON,
			RequestedAt:        now,
			FinishedAt:         &finishedAt,
		})
		if txErr != nil {
			return txErr
		}
		if _, txErr = s.sessions.CloseSession(txCtx, sess.ID, endReason, now); txErr != nil {
			return txErr
		}
		if txErr = s.stores.Authz.RemoveSessionFromOpenThreads(txCtx, sess.ID); txErr != nil {
			return txErr
		}
		created = act
		return nil
	})
	if err != nil {
		return domain.Action{}, false, err
	}
	if !moved {
		return domain.Action{}, false, domain.Conflict(
			apiv3.CodeSessionWaking,
			fmt.Sprintf("Session %d is waking up.", sess.ID),
			"Nothing to end: a handoff launch already took this session. Retry once the successor is running.",
		)
	}
	return created, true, nil
}
