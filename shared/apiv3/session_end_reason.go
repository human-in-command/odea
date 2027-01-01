package apiv3

import (
	"fmt"
	"strings"
)

// SessionEndReason classifies why a session ended. New writes use only the
// seven active reasons; detached and restarted are legacy values kept readable
// for historical rows.
type SessionEndReason string

const (
	SessionEndStopRequested SessionEndReason = "stop_requested"
	SessionEndHandoff       SessionEndReason = "handoff"
	SessionEndHibernated    SessionEndReason = "hibernated"
	SessionEndSessionLeft   SessionEndReason = "session_left"
	SessionEndFailed        SessionEndReason = "failed"
	SessionEndExpired       SessionEndReason = "expired"
	SessionEndTokenRevoked  SessionEndReason = "token_revoked"

	// Legacy values: accepted on read, never written by new code.
	SessionEndDetached  SessionEndReason = "detached"
	SessionEndRestarted SessionEndReason = "restarted"
)

func AllSessionEndReasons() []SessionEndReason {
	return []SessionEndReason{
		SessionEndStopRequested,
		SessionEndHandoff,
		SessionEndHibernated,
		SessionEndSessionLeft,
		SessionEndFailed,
		SessionEndExpired,
		SessionEndTokenRevoked,
		SessionEndDetached,
		SessionEndRestarted,
	}
}

func WrittenSessionEndReasons() []SessionEndReason {
	return []SessionEndReason{
		SessionEndStopRequested,
		SessionEndHandoff,
		SessionEndHibernated,
		SessionEndSessionLeft,
		SessionEndFailed,
		SessionEndExpired,
		SessionEndTokenRevoked,
	}
}

func (r SessionEndReason) Valid() bool {
	switch r {
	case SessionEndStopRequested,
		SessionEndHandoff,
		SessionEndHibernated,
		SessionEndSessionLeft,
		SessionEndFailed,
		SessionEndExpired,
		SessionEndTokenRevoked,
		SessionEndDetached,
		SessionEndRestarted:
		return true
	default:
		return false
	}
}

func (r SessionEndReason) IsWritten() bool {
	switch r {
	case SessionEndStopRequested,
		SessionEndHandoff,
		SessionEndHibernated,
		SessionEndSessionLeft,
		SessionEndFailed,
		SessionEndExpired,
		SessionEndTokenRevoked:
		return true
	default:
		return false
	}
}

func ParseSessionEndReason(raw string) (SessionEndReason, error) {
	r := SessionEndReason(strings.ToLower(strings.TrimSpace(raw)))
	if !r.Valid() {
		return "", fmt.Errorf("unknown session end reason %q", raw)
	}
	return r, nil
}
