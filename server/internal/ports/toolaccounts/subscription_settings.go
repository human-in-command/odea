package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type SubscriptionSettings interface {
	CheckSubscriptionSetting(ctx context.Context, ownerUserID, accountID int64, setting domain.SubscriptionSettingName, value string) (current, asked string, err error)
	ApplySubscriptionSetting(ctx context.Context, actor domain.Actor, accountID int64, setting domain.SubscriptionSettingName, value string) error
}
