package auth

import (
	"time"

	"odea/server/internal/domain"
)

type AccessLinkEvent struct {
	ActorUserID int64
	Link        domain.AccessLink
	Action      domain.AuditAction
	At          time.Time
	IP          string
	Origin      string
	Browser     string
}
