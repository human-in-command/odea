package auth

import "context"

type AccessLinkAudit interface {
	RecordAccessLinkEvent(ctx context.Context, event AccessLinkEvent) error
}
