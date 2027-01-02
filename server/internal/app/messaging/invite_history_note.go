package messaging

import (
	"strings"

	"odea/server/internal/domain"
)

func (result inviteTxResult) withHistoryWarning(code domain.InviteWarningCode, warning string) ([]domain.InviteWarningCode, string) {
	return domain.JoinInviteWarningCodes(result.historyCode, code), strings.TrimSpace(result.historyNote + " " + warning)
}
