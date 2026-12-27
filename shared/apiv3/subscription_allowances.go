package apiv3

type SubscriptionAllowance struct {
	ID              *int64                 `json:"id,omitempty"`
	QuotaKey        string                 `json:"quota_key"`
	Kind            AllowanceKind          `json:"kind"`
	Payer           AllowancePayer         `json:"payer"`
	MeasureOrigin   AllowanceMeasureOrigin `json:"measure_origin"`
	MeasureKnown    bool                   `json:"measure_known"`
	Window          *string                `json:"window,omitempty"`
	UsedShare       *float64               `json:"used_share,omitempty"`
	UsedUnit        *AllowancePlanUnit     `json:"used_unit,omitempty"`
	RenewsAt        *string                `json:"renews_at,omitempty"`
	RemainingAmount *float64               `json:"remaining_amount,omitempty"`
	Currency        *string                `json:"currency,omitempty"`
	ExpiresAt       *string                `json:"expires_at,omitempty"`
	AvailableSlots  *int                   `json:"available_slots,omitempty"`
	MaxSlots        *int                   `json:"max_slots,omitempty"`
	MeasuredAt      *string                `json:"measured_at,omitempty"`
}
