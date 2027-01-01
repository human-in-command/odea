package messaging

import (
	"strings"

	"odea/server/internal/domain"
)

func (result inviteTxResult) withHistoryNote(warning string) string {
	if !result.isHistoryWithheld {
		return warning
	}
	return strings.TrimSpace(domain.InviteHistoryWithheld + " " + warning)
}
