package postgres

import (
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

const accountReadingsSQL = `
	EXISTS (SELECT 1 FROM quotas rq WHERE rq.tool_account_id = ta.id AND rq.utilization IS NOT NULL
	        AND rq.source NOT IN ('out_of_credit', 'backoff')) AS share_read,
	EXISTS (SELECT 1 FROM quotas rq WHERE rq.tool_account_id = ta.id AND rq.utilization IS NULL
	        AND rq.resets_at IS NOT NULL AND rq.source NOT IN ('out_of_credit', 'backoff')) AS shareless_read`

type accountReadings struct {
	ShareRead bool `json:"share_read"`
	Shareless bool `json:"shareless_read"`
}

func (r accountReadings) mark(acc domain.ToolAccount) domain.ToolAccount {
	acc.RemainderUnreadable = !domain.RemainderReadable(acc, r.ShareRead, r.Shareless)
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
