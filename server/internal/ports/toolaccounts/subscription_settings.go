package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type SettingProposal struct {
	AccountID int64
	Setting   apiv3.SubscriptionSetting
	Value     string
	Why       string
	ThreadID  int64
}

type SubscriptionSettings interface {
	CheckSubscriptionSetting(ctx context.Context, ownerUserID, accountID int64, setting apiv3.SubscriptionSetting, value string) (current, asked string, err error)
	ApplySubscriptionSetting(ctx context.Context, actor domain.Actor, accountID int64, setting apiv3.SubscriptionSetting, value string) error
}
