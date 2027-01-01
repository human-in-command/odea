package shared

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/domain"
)

type keyUsageReader interface {
	ListOwnerKeyUsage(ctx context.Context, ownerUserID int64, accountIDs []int64, since, until time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error)
}

type KeyCredit struct {
	Usage    keyUsageReader
	Location *time.Location
	Logger   *slog.Logger
}

func (k *KeyCredit) Zone() *time.Location {
	if k == nil {
		return nil
	}
	return k.Location
}

func (k *KeyCredit) With(ctx context.Context, ownerUserID int64, accounts []domain.ToolAccount, quotas []domain.QuotaWindow, now time.Time) []domain.QuotaWindow {
	if k == nil || k.Usage == nil {
		return quotas
	}
	accountIDs, since := domain.KeyCreditSpend(accounts, now, k.Location)
	if len(accountIDs) == 0 {
		return quotas
	}
	sessions, _, err := k.Usage.ListOwnerKeyUsage(ctx, ownerUserID, accountIDs, since, now.Add(time.Minute))
	if err != nil {
		if k.Logger != nil {
			k.Logger.WarnContext(ctx, "key spending not read, the keys stay behind the subscriptions", slog.String("error", err.Error()))
		}
		return quotas
	}
	out := append([]domain.QuotaWindow{}, quotas...)
	for _, acc := range accounts {
		if window, estimated := domain.KeyCreditWindow(acc, sessions, now, k.Location); estimated {
			out = append(out, domain.AtLeastMeasured(window, quotas, now))
		}
	}
	return out
}
