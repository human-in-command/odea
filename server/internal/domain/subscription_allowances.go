package domain

import (
	"sort"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type SubscriptionAllowance struct {
	ID              int64
	ToolAccountID   int64
	QuotaKey        string
	Kind            AllowanceKind
	Payer           AllowancePayer
	MeasureOrigin   AllowanceMeasureOrigin
	WindowName      string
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

func NormalizeAllowanceQuotaKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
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
		QuotaKey:        NormalizeAllowanceQuotaKey(a.QuotaKey),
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
	if win := strings.TrimSpace(a.WindowName); win != "" {
		out.Window = &win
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
			if allowance.Payer != AllowancePayerFree {
				return BillingTierPaid
			}
		}
		return BillingTierFree
	}
	return NormalizeBillingTier(acc.BillingTier, acc.Type)
}

func AllowanceForQuotaKey(acc ToolAccount, quotaKey string) (SubscriptionAllowance, bool) {
	target := NormalizeAllowanceQuotaKey(quotaKey)
	for _, allowance := range acc.Allowances {
		if NormalizeAllowanceQuotaKey(allowance.QuotaKey) == target {
			allowance.QuotaKey = target
			return allowance, true
		}
	}
	return SubscriptionAllowance{}, false
}

func ResolveAccountAllowances(acc ToolAccount, windows []QuotaWindow, installations []Installation, now time.Time) []SubscriptionAllowance {
	if len(acc.Allowances) > 0 {
		out := make([]SubscriptionAllowance, 0, len(acc.Allowances))
		for _, allowance := range acc.Allowances {
			allowance.QuotaKey = NormalizeAllowanceQuotaKey(allowance.QuotaKey)
			out = append(out, enrichPersistedAllowance(acc.ID, allowance, windows, installations, now))
		}
		keys := AccountQuotaKeys(acc.Type, acc.Provider)
		sort.SliceStable(out, func(i, j int) bool {
			return QuotaKeyPosition(keys, out[i].QuotaKey) < QuotaKeyPosition(keys, out[j].QuotaKey)
		})
		return out
	}
	if strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeLocal) {
		return []SubscriptionAllowance{resolveLocalSlotsAllowance(acc.ID, installations)}
	}
	return inferAllowances(acc, windows, now)
}

func inferAllowances(acc ToolAccount, windows []QuotaWindow, now time.Time) []SubscriptionAllowance {
	payer := AllowancePayerPaid
	if EffectiveAccountBillingTier(acc) == BillingTierFree {
		payer = AllowancePayerFree
	}
	unmeasured := func(key string) SubscriptionAllowance {
		return SubscriptionAllowance{
			ToolAccountID: acc.ID,
			QuotaKey:      key,
			Kind:          AllowanceKindPlan,
			Payer:         payer,
			MeasureOrigin: AllowanceMeasureOriginRead,
		}
	}
	general, hasGeneral := matchQuotaWindowForKey(acc.ID, "", windows, now, false)
	credit, hasCredit := matchQuotaWindowForKey(acc.ID, "", windows, now, true)
	pools := AccountQuotaPools(acc.Type, acc.Provider)
	measured := hasGeneral
	out := make([]SubscriptionAllowance, 0, len(pools)+1)
	for _, pool := range pools {
		win, ok := matchQuotaWindowForKey(acc.ID, pool, windows, now, false)
		if hasGeneral && (!ok || betterAllowanceWindow(general, win)) {
			win, ok = general, true
		}
		if !ok {
			out = append(out, unmeasured(pool))
			continue
		}
		measured = true
		out = append(out, allowanceFromQuotaWindow(acc.ID, pool, payer, win))
	}
	switch {
	case hasCredit && !measured:
		return []SubscriptionAllowance{allowanceFromQuotaWindow(acc.ID, "", payer, credit)}
	case len(pools) > 0 && hasCredit:
		return append(out, allowanceFromQuotaWindow(acc.ID, "", payer, credit))
	case len(pools) > 0:
		return out
	case hasGeneral:
		return []SubscriptionAllowance{allowanceFromQuotaWindow(acc.ID, "", payer, general)}
	}
	return []SubscriptionAllowance{unmeasured("")}
}

func enrichPersistedAllowance(accountID int64, allowance SubscriptionAllowance, windows []QuotaWindow, installations []Installation, now time.Time) SubscriptionAllowance {
	if allowance.MeasureOrigin != AllowanceMeasureOriginRead {
		return allowance
	}
	switch allowance.Kind {
	case AllowanceKindPlan:
		if win, ok := matchQuotaWindowForKey(accountID, allowance.QuotaKey, windows, now, false); ok {
			enriched := allowanceFromQuotaWindow(accountID, allowance.QuotaKey, allowance.Payer, win)
			allowance.WindowName = enriched.WindowName
			allowance.UsedShare = enriched.UsedShare
			allowance.UsedUnit = enriched.UsedUnit
			allowance.RenewsAt = enriched.RenewsAt
			allowance.MeasuredAt = enriched.MeasuredAt
		}
	case AllowanceKindCredit:
		if win, ok := matchQuotaWindowForKey(accountID, allowance.QuotaKey, windows, now, true); ok {
			measured := win.MeasuredAt.UTC()
			allowance.WindowName = win.WindowName
			allowance.RemainingAmount = win.Utilization
			allowance.ExpiresAt = win.ResetsAt
			allowance.MeasuredAt = &measured
		}
	case AllowanceKindSlots:
		slots := resolveLocalSlotsAllowance(accountID, installations)
		allowance.AvailableSlots = slots.AvailableSlots
		allowance.MaxSlots = slots.MaxSlots
		allowance.MeasuredAt = slots.MeasuredAt
	}
	return allowance
}

func resolveLocalSlotsAllowance(accountID int64, installations []Installation) SubscriptionAllowance {
	out := SubscriptionAllowance{
		ToolAccountID: accountID,
		QuotaKey:      "",
		Kind:          AllowanceKindSlots,
		Payer:         AllowancePayerFree,
		MeasureOrigin: AllowanceMeasureOriginRead,
	}
	for _, inst := range installations {
		for _, instAcc := range inst.Accounts {
			if instAcc.ToolAccountID != accountID {
				continue
			}
			if instAcc.AvailableSlots != nil || instAcc.MaxSlots != nil {
				out.AvailableSlots = instAcc.AvailableSlots
				out.MaxSlots = instAcc.MaxSlots
				out.MeasuredAt = instAcc.MeasuredAt
				return out
			}
		}
	}
	return out
}

func selectQuotaWindowsByScope(accountID int64, windows []QuotaWindow, now time.Time) map[string]QuotaWindow {
	byScope := make(map[string]QuotaWindow)
	for _, win := range windows {
		if win.ToolAccountID != accountID {
			continue
		}
		if !now.IsZero() && win.ResetsAt != nil && !win.ResetsAt.After(now) {
			continue
		}
		scope := NormalizeAllowanceQuotaKey(win.Scope)
		prev, exists := byScope[scope]
		if !exists || betterAllowanceWindow(win, prev) {
			byScope[scope] = win
		}
	}
	return byScope
}

func isCreditBalanceWindow(win QuotaWindow) bool {
	low := strings.ToLower(strings.TrimSpace(win.WindowName))
	return strings.HasPrefix(low, "solde") || strings.HasPrefix(low, "balance")
}

func betterAllowanceWindow(candidate, prev QuotaWindow) bool {
	candBalance := isCreditBalanceWindow(candidate)
	prevBalance := isCreditBalanceWindow(prev)
	if candBalance != prevBalance {
		return !candBalance
	}
	if candidate.Utilization != nil && prev.Utilization == nil {
		return true
	}
	if candidate.Utilization == nil && prev.Utilization != nil {
		return false
	}
	if candidate.Utilization != nil && prev.Utilization != nil && *candidate.Utilization != *prev.Utilization {
		return *candidate.Utilization > *prev.Utilization
	}
	if candidate.ResetsAt != nil && prev.ResetsAt == nil {
		return true
	}
	if candidate.ResetsAt == nil && prev.ResetsAt != nil {
		return false
	}
	if candidate.ResetsAt != nil && prev.ResetsAt != nil && !candidate.ResetsAt.Equal(*prev.ResetsAt) {
		return candidate.ResetsAt.After(*prev.ResetsAt)
	}
	return candidate.WindowName < prev.WindowName
}

func matchQuotaWindowForKey(accountID int64, quotaKey string, windows []QuotaWindow, now time.Time, balance bool) (QuotaWindow, bool) {
	var kind []QuotaWindow
	for _, win := range windows {
		if isCreditBalanceWindow(win) == balance {
			kind = append(kind, win)
		}
	}
	win, ok := selectQuotaWindowsByScope(accountID, kind, now)[NormalizeAllowanceQuotaKey(quotaKey)]
	return win, ok
}

func allowanceFromQuotaWindow(accountID int64, quotaKey string, payer AllowancePayer, win QuotaWindow) SubscriptionAllowance {
	measured := win.MeasuredAt.UTC()
	if isCreditBalanceWindow(win) {
		return SubscriptionAllowance{
			ToolAccountID:   accountID,
			QuotaKey:        quotaKey,
			Kind:            AllowanceKindCredit,
			Payer:           payer,
			MeasureOrigin:   AllowanceMeasureOriginRead,
			WindowName:      win.WindowName,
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
		QuotaKey:      quotaKey,
		Kind:          AllowanceKindPlan,
		Payer:         payer,
		MeasureOrigin: AllowanceMeasureOriginRead,
		WindowName:    win.WindowName,
		UsedShare:     win.Utilization,
		UsedUnit:      usedUnit,
		RenewsAt:      win.ResetsAt,
		MeasuredAt:    &measured,
	}
}
