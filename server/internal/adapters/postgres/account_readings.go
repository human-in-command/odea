package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const accountShareReadSQL = `EXISTS (SELECT 1 FROM quotas rq WHERE rq.tool_account_id = ta.id
	AND rq.utilization IS NOT NULL AND rq.source NOT IN ('out_of_credit', 'backoff'))`

const accountSharelessSQL = `EXISTS (SELECT 1 FROM quotas rq WHERE rq.tool_account_id = ta.id
	AND rq.utilization IS NULL AND rq.resets_at IS NOT NULL AND rq.source NOT IN ('out_of_credit', 'backoff'))`

const accountKeyTermsSQL = `COALESCE(ta.unused_credit, '') AS unused_credit, COALESCE(ta.at_zero, '') AS at_zero,
	COALESCE(ta.credit_per_month_usd, 0) AS credit_per_month_usd,
	COALESCE(to_char(ta.credit_renews_on, 'YYYY-MM-DD'), '') AS credit_renews_on`

const accountReadingsSQL = accountShareReadSQL + ` AS share_read, ` + accountSharelessSQL + ` AS shareless_read, ` + accountKeyTermsSQL

func markAccountRemainder(ctx context.Context, querier Querier, acc domain.ToolAccount) (domain.ToolAccount, error) {
	var readings accountReadings
	if err := querier.QueryRow(ctx, `SELECT `+accountReadingsSQL+` FROM tool_accounts ta WHERE ta.id = $1`, acc.ID).Scan(
		&readings.ShareRead, &readings.Shareless, &readings.UnusedCredit, &readings.AtZero,
		&readings.CreditPerMonthUSD, &readings.CreditRenewsOn,
	); err != nil {
		return acc, fmt.Errorf("read what account %d reports: %w", acc.ID, err)
	}
	return readings.mark(acc), nil
}

type accountReadings struct {
	ShareRead    bool               `json:"share_read"`
	Shareless    bool               `json:"shareless_read"`
	UnusedCredit apiv3.UnusedCredit `json:"unused_credit"`
	AtZero       apiv3.AtZero       `json:"at_zero"`

	CreditPerMonthUSD float64 `json:"credit_per_month_usd"`
	CreditRenewsOn    string  `json:"credit_renews_on"`
}

func (r accountReadings) mark(acc domain.ToolAccount) domain.ToolAccount {
	acc.RemainderUnreadable = !domain.RemainderReadable(acc, r.ShareRead, r.Shareless)
	acc.UnusedCredit, acc.AtZero = r.UnusedCredit, r.AtZero
	acc.CreditPerMonthUSD, acc.CreditRenewsOn = r.CreditPerMonthUSD, r.CreditRenewsOn
	return acc
}

type bundleCreditJSONRow struct {
	OwnerUserID           int64            `json:"owner_user_id"`
	ToolAccountID         int64            `json:"tool_account_id"`
	Provider              string           `json:"provider"`
	Type                  string           `json:"type"`
	BillingTier           string           `json:"billing_tier"`
	BillingTierOverride   string           `json:"billing_tier_override"`
	Capabilities          *json.RawMessage `json:"capabilities"`
	Suspended             bool             `json:"suspended"`
	Resumed               bool             `json:"resumed"`
	SwitchesSessionsSince *time.Time       `json:"switches_sessions_since"`
	Scope                 *string          `json:"scope"`
	WindowName            *string          `json:"window_name"`
	Utilization           *float64         `json:"utilization"`
	ResetsAt              *time.Time       `json:"resets_at"`
	MeasuredAt            *time.Time       `json:"measured_at"`
	accountReadings
}
