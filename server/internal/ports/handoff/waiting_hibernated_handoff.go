package handoff

import "odea/server/internal/domain"

type WaitingHibernatedHandoff struct {
	HandoffID    int64
	SessionID    int64
	WakeThreadID int64
	Cause        domain.WakeWaitCause
}
