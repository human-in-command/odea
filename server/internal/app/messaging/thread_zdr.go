package messaging

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// inviteThreadWarning is launchThreadWarning for an invitation, already accepted: a read
// that fails loses the warning, not the line the thread will get.
func (s *Service) inviteThreadWarning(ctx context.Context, actor domain.Actor, thread domain.Thread, invited domain.ThreadParticipant, history bool) (domain.InviteWarningCode, string) {
	if thread.OwnerUserID == nil || *thread.OwnerUserID != actor.UserID || s.stores.ThreadZDR == nil {
		return "", ""
	}
	state, err := s.stores.ThreadZDR.LoadThreadZDR(ctx, *thread.OwnerUserID, ports.ThreadZDRScope{ThreadID: thread.ID})
	if err != nil || state == nil {
		if err != nil && s.logger != nil {
			s.logger.Warn("thread ZDR warning not read", "thread_id", thread.ID, "error", err.Error())
		}
		return "", ""
	}
	return state.ArrivalNotice(thread.ID, history, func(m domain.ThreadSession) bool {
		return m.AgentID == invited.AgentID && (invited.SessionID == nil || *invited.SessionID == m.SessionID)
	})
}
