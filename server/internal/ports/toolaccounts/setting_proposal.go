package toolaccounts

import "odea/server/internal/domain"

type SettingProposal struct {
	AccountID int64
	Setting   domain.SubscriptionSettingName
	Value     string
	Why       string
	ThreadID  int64
}
