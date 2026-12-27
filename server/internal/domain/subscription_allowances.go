package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

type SubscriptionAllowance struct {
	ID              int64
	ToolAccountID   int64
	Kind            AllowanceKind
	Payer           AllowancePayer
	MeasureOrigin   AllowanceMeasureOrigin
	UsedShare       *float64
	UsedUnit        *AllowancePlanUnit
	RenewsAt        *time.Time
	RemainingAmount *float64
	Currency        string
	ExpiresAt       *time.Time
	AvailableSlots  *int
	MaxSlots        *int
	MeasuredAt      *time.Time
}

func (a SubscriptionAllowance) MeasureKnown() bool {
	switch a.Kind {
	case AllowanceKindPlan:
		return a.UsedShare != nil
	case AllowanceKindCredit:
		return a.RemainingAmount != nil
	case AllowanceKindSlots:
		return a.AvailableSlots != nil || a.MaxSlots != nil
	default:
		return false
	}
}

func (a SubscriptionAllowance) ToAPIV3() apiv3.SubscriptionAllowance {
	out := apiv3.SubscriptionAllowance{
		Kind:            a.Kind,
		Payer:           a.Payer,
		MeasureOrigin:   a.MeasureOrigin,
		MeasureKnown:    a.MeasureKnown(),
		UsedShare:       a.UsedShare,
		UsedUnit:        a.UsedUnit,
		RemainingAmount: a.RemainingAmount,
		AvailableSlots:  a.AvailableSlots,
		MaxSlots:        a.MaxSlots,
	}
	if a.ID > 0 {
		id := a.ID
		out.ID = &id
	}
	if a.RenewsAt != nil && !a.RenewsAt.IsZero() {
		formatted := a.RenewsAt.UTC().Format(time.RFC3339Nano)
		out.RenewsAt = &formatted
	}
	if cur := strings.TrimSpace(a.Currency); cur != "" {
		out.Currency = &cur
	}
	if a.ExpiresAt != nil && !a.ExpiresAt.IsZero() {
		formatted := a.ExpiresAt.UTC().Format(time.RFC3339Nano)
		out.ExpiresAt = &formatted
	}
	if a.MeasuredAt != nil && !a.MeasuredAt.IsZero() {
		formatted := a.MeasuredAt.UTC().Format(time.RFC3339Nano)
		out.MeasuredAt = &formatted
	}
	return out
}

func DerivedBillingTierFromAllowances(acc ToolAccount) BillingTier {
	if strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeLocal) {
		return BillingTierLocal
	}
	if len(acc.Allowances) > 0 {
		for _, allowance := range acc.Allowances {
			if allowance.Payer == AllowancePayerFree {
				return BillingTierFree
			}
		}
		return BillingTierPaid
	}
	return NormalizeBillingTier(acc.BillingTier, acc.Type)
}

func ResolveAccountAllowances(acc ToolAccount, windows []QuotaWindow, installations []Installation) []SubscriptionAllowance {
	if len(acc.Allowances) > 0 {
		out := make([]SubscriptionAllowance, len(acc.Allowances))
		copy(out, acc.Allowances)
		return out
	}
	if strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeLocal) {
		return []SubscriptionAllowance{resolveLocalSlotsAllowance(acc.ID, installations)}
	}
	payer := AllowancePayerPaid
	if EffectiveAccountBillingTier(acc) == BillingTierFree {
		payer = AllowancePayerFree
	}
	if win, ok := latestQuotaWindowForAccount(acc.ID, windows); ok {
		return []SubscriptionAllowance{allowanceFromQuotaWindow(acc.ID, payer, win)}
	}
	return []SubscriptionAllowance{{
		ToolAccountID: acc.ID,
		Kind:          AllowanceKindPlan,
		Payer:         payer,
		MeasureOrigin: AllowanceMeasureOriginRead,
	}}
}

func resolveLocalSlotsAllowance(accountID int64, installations []Installation) SubscriptionAllowance {
	out := SubscriptionAllowance{
		ToolAccountID: accountID,
		Kind:          AllowanceKindSlots,
		Payer:         AllowancePayerFree,
		MeasureOrigin: AllowanceMeasureOriginRead,
	}
	for _, inst := range installations {
		for _, ia := range inst.Accounts {
			if ia.ToolAccountID != accountID {
				continue
			}
			if ia.AvailableSlots != nil || ia.MaxSlots != nil {
				out.AvailableSlots = ia.AvailableSlots
				out.MaxSlots = ia.MaxSlots
				out.MeasuredAt = ia.MeasuredAt
				return out
			}
		}
	}
	return out
}

func latestQuotaWindowForAccount(accountID int64, windows []QuotaWindow) (QuotaWindow, bool) {
	var (
		best  QuotaWindow
		found bool
	)
	for _, win := range windows {
		if win.ToolAccountID != accountID {
			continue
		}
		if !found || win.MeasuredAt.After(best.MeasuredAt) {
			best = win
			found = true
		}
	}
	return best, found
}

func allowanceFromQuotaWindow(accountID int64, payer AllowancePayer, win QuotaWindow) SubscriptionAllowance {
	measured := win.MeasuredAt.UTC()
	low := strings.ToLower(strings.TrimSpace(win.WindowName))
	if strings.HasPrefix(low, "solde") || strings.HasPrefix(low, "balance") {
		return SubscriptionAllowance{
			ToolAccountID:   accountID,
			Kind:            AllowanceKindCredit,
			Payer:           payer,
			MeasureOrigin:   AllowanceMeasureOriginRead,
			RemainingAmount: win.Utilization,
			ExpiresAt:       win.ResetsAt,
			MeasuredAt:      &measured,
		}
	}
	unit := AllowancePlanUnitPercent
	var usedUnit *AllowancePlanUnit
	if win.Utilization != nil {
		usedUnit = &unit
	}
	return SubscriptionAllowance{
		ToolAccountID: accountID,
		Kind:          AllowanceKindPlan,
		Payer:         payer,
		MeasureOrigin: AllowanceMeasureOriginRead,
		UsedShare:     win.Utilization,
		UsedUnit:      usedUnit,
		RenewsAt:      win.ResetsAt,
		MeasuredAt:    &measured,
	}
}
