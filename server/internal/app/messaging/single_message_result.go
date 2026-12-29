package messaging

import "odea/server/internal/domain"

type SingleMessageResult struct {
	Message   domain.Message
	Thread    domain.Thread
	ReadsFrom int64
}
