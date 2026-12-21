package orchestration

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// launchThreadWarning warns whoever launches a session into a thread where a client's
// project meets a subscription that is not ZDR.
func (s *Service) launchThreadWarning(ctx context.Context, ownerUserID int64, launched domain.ThreadSession) (string, error) {
	if launched.ThreadID <= 0 || s.stores.ThreadZDR == nil {
		return "", nil
	}
	state, err := s.stores.ThreadZDR.LoadThreadZDR(ctx, ownerUserID, ports.ThreadZDRScope{ThreadID: launched.ThreadID})
	if err != nil || state == nil || len(state.Sessions) == 0 {
		return "", err
	}
	state.Sessions = append(state.Sessions, launched)
	return state.ArrivalWarning(launched.ThreadID, true, func(m domain.ThreadSession) bool { return m.SessionID == 0 }), nil
}
