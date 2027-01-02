package messaging

import "strings"

func (result inviteTxResult) withHistoryNote(warning string) string {
	return strings.TrimSpace(result.historyNote + " " + warning)
}
