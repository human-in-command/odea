package orchestration

import "odea/server/internal/domain"

type WokenMessage struct {
	Msg         domain.Message
	ReplyParent *int64
}
