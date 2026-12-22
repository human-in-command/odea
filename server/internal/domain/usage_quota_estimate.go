package domain

import (
	"math"
	"sort"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const minEmpiricalMarginMeasures = 3

// EmpiricalRatioSpreadMargin computes the error margin (in +/- quota percentage
// points) purely from observed data:
//
//  1. Gauge step resolution: when every reading in the series is an integer
//     percentage, each endpoint reading carries +/-1 point resolution, so a
//     delta across two readings carries 2 * gaugeStepPerReading points.
//  2. Empirical ratio dispersion: across M >= 3 non-reset intervals between
//     consecutive gauge readings that have positive session activity
//     (ratio_j = gauge_delta_j / sum_weights_j), the 80% interquantile half-spread
//     ((p90 - p10) / 2) multiplied by totalWeight bounds how widely the
//     gauge-to-weight conversion varied across observed intervals.
//
// No guessed constant weights are added; unpriced and unsplit portions are
// counted and exposed separately.
func EmpiricalRatioSpreadMargin(ratios []float64, totalWeight, gaugeStepPerReading float64) float64 {
	gaugeStepDelta := 2 * math.Max(0, gaugeStepPerReading)
	if len(ratios) < minEmpiricalMarginMeasures || totalWeight <= 0 {
		return Round2(gaugeStepDelta)
	}
	sorted := make([]float64, len(ratios))
	copy(sorted, ratios)
	sort.Float64s(sorted)
	spreadRatio := (quantile(sorted, quotaMarginHigh) - quantile(sorted, quotaMarginLow)) / 2
	if spreadRatio < 0 {
		spreadRatio = 0
	}
	return Round2(gaugeStepDelta + spreadRatio*totalWeight)
}

type accountMinuteWeight struct {
	at     time.Time
	weight float64
}

type paidAccountSessionAcc struct {
	sumW      float64
	unpricedW float64
	unsplitW  float64
	sessions  map[int64]float64
	minutes   []accountMinuteWeight
}

// BuildPaidQuotaEstimatesAndShares evaluates each paid subscription against its
// primary quota_history gauge, computes the empirical error margin and measure
// counts, and distributes the observed gauge delta proportionally across
// sessions (returning per-session shares and per-session margins).
func BuildPaidQuotaEstimatesAndShares(
	accounts []PaidQuotaAccountInput,
	samples []QuotaHistorySample,
	sessions []SessionWeightInput,
) ([]apiv3.UsagePaidQuotaEstimate, map[int64]float64, map[int64]float64) {
	cat := ActiveModelCatalog()
	accByID, uniqueProvAcc := collectPaidAccountIndex(accounts, samples, sessions)
	seriesByAcc := selectPrimaryQuotaSeriesByAccount(samples)
	sessByAcc := accumulatePaidSessionWeights(cat, sessions, accByID, uniqueProvAcc)

	allIDs := make([]int64, 0, len(accByID))
	for id := range accByID {
		allIDs = append(allIDs, id)
	}
	sort.Slice(allIDs, func(i, j int) bool { return allIDs[i] < allIDs[j] })

	estimates := make([]apiv3.UsagePaidQuotaEstimate, 0, len(allIDs))
	shares := make(map[int64]float64)
	margins := make(map[int64]float64)
	for _, accID := range allIDs {
		est := evaluatePaidAccountQuota(accByID[accID], seriesByAcc[accID], sessByAcc[accID], shares, margins)
		estimates = append(estimates, est)
	}
	return estimates, shares, margins
}

func collectPaidAccountIndex(
	accounts []PaidQuotaAccountInput,
	samples []QuotaHistorySample,
	sessions []SessionWeightInput,
) (map[int64]PaidQuotaAccountInput, map[string]int64) {
	accByID := make(map[int64]PaidQuotaAccountInput, len(accounts))
	for _, a := range accounts {
		if a.AccountID <= 0 {
			continue
		}
		a.Provider = strings.ToLower(strings.TrimSpace(a.Provider))
		accByID[a.AccountID] = a
	}
	for _, s := range samples {
		if s.ToolAccountID <= 0 {
			continue
		}
		if _, _, _, ok := PrimaryQuotaWindowForProvider(s.Provider); !ok {
			continue
		}
		if _, exists := accByID[s.ToolAccountID]; !exists {
			accByID[s.ToolAccountID] = PaidQuotaAccountInput{
				AccountID: s.ToolAccountID,
				Provider:  strings.ToLower(strings.TrimSpace(s.Provider)),
			}
		}
	}
	for _, s := range sessions {
		if s.ToolAccountID == nil || *s.ToolAccountID <= 0 {
			continue
		}
		if _, exists := accByID[*s.ToolAccountID]; !exists {
			accByID[*s.ToolAccountID] = PaidQuotaAccountInput{
				AccountID: *s.ToolAccountID,
				Provider:  strings.ToLower(strings.TrimSpace(s.Provider)),
			}
		}
	}
	counts := make(map[string]int, len(accByID))
	first := make(map[string]int64, len(accByID))
	for id, a := range accByID {
		if a.Provider == "" {
			continue
		}
		counts[a.Provider]++
		first[a.Provider] = id
	}
	unique := make(map[string]int64, len(first))
	for prov, id := range first {
		if counts[prov] == 1 {
			unique[prov] = id
		}
	}
	return accByID, unique
}

func selectPrimaryQuotaSeriesByAccount(samples []QuotaHistorySample) map[int64][]QuotaHistorySample {
	type seriesKey struct {
		accountID int64
		scope     string
	}
	grouped := make(map[seriesKey][]QuotaHistorySample)
	for _, s := range samples {
		prov := strings.ToLower(strings.TrimSpace(s.Provider))
		wantWin, wantScope, _, ok := PrimaryQuotaWindowForProvider(prov)
		if !ok || NormalizeQuotaWindow(s.Window) != wantWin {
			continue
		}
		normScope := strings.ToLower(strings.TrimSpace(s.Scope))
		if wantScope != "" && normScope != "" && !strings.Contains(normScope, wantScope) {
			continue
		}
		k := seriesKey{accountID: s.ToolAccountID, scope: normScope}
		grouped[k] = append(grouped[k], s)
	}
	bestScope := make(map[int64]string)
	out := make(map[int64][]QuotaHistorySample)
	for k, series := range grouped {
		sort.SliceStable(series, func(i, j int) bool {
			return series[i].MeasuredAt.Before(series[j].MeasuredAt)
		})
		prev, exists := out[k.accountID]
		if !exists || len(series) > len(prev) || (len(series) == len(prev) && (ComputePositiveQuotaDelta(series) > ComputePositiveQuotaDelta(prev) || (ComputePositiveQuotaDelta(series) == ComputePositiveQuotaDelta(prev) && k.scope < bestScope[k.accountID]))) {
			bestScope[k.accountID] = k.scope
			out[k.accountID] = series
		}
	}
	return out
}

func accumulatePaidSessionWeights(
	cat *ModelCatalog,
	sessions []SessionWeightInput,
	accByID map[int64]PaidQuotaAccountInput,
	uniqueProvAcc map[string]int64,
) map[int64]*paidAccountSessionAcc {
	out := make(map[int64]*paidAccountSessionAcc, len(accByID))
	for _, s := range sessions {
		var accID int64
		if s.ToolAccountID != nil && *s.ToolAccountID > 0 {
			if _, ok := accByID[*s.ToolAccountID]; ok {
				accID = *s.ToolAccountID
			}
		} else {
			accID = uniqueProvAcc[strings.ToLower(strings.TrimSpace(s.Provider))]
		}
		if accID == 0 {
			continue
		}
		w, unpriced, unsplit := cat.ComputeSessionQuotaWeightBreakdown(s)
		if w <= 0 {
			continue
		}
		acc := out[accID]
		if acc == nil {
			acc = &paidAccountSessionAcc{sessions: make(map[int64]float64)}
			out[accID] = acc
		}
		acc.sumW += w
		acc.unpricedW += unpriced
		acc.unsplitW += unsplit
		acc.sessions[s.SessionID] += w
		for _, m := range s.Minutes {
			if mw := cat.ComputeMinuteQuotaWeight(s.Tool, s.Model, s.Level, m); mw > 0 {
				acc.minutes = append(acc.minutes, accountMinuteWeight{at: m.Minute, weight: mw})
			}
		}
	}
	return out
}

func gaugeResolutionStep(series []QuotaHistorySample) float64 {
	for _, s := range series {
		if s.Utilization != math.Trunc(s.Utilization) {
			return 0
		}
	}
	return 1.0
}

func collectCalibrationRatios(series []QuotaHistorySample, mins []accountMinuteWeight) []float64 {
	if len(series) < 2 || len(mins) == 0 {
		return nil
	}
	var ratios []float64
	for j := 1; j < len(series); j++ {
		prev, cur := series[j-1], series[j]
		if prev.ResetsAt != nil && cur.ResetsAt != nil && cur.ResetsAt.Sub(*prev.ResetsAt) > 5*time.Minute {
			continue
		}
		if cur.Utilization < prev.Utilization {
			continue
		}
		var dw float64
		for _, m := range mins {
			if !m.at.Before(prev.MeasuredAt) && m.at.Before(cur.MeasuredAt) {
				dw += m.weight
			}
		}
		if dw > 0 {
			ratios = append(ratios, (cur.Utilization-prev.Utilization)/dw)
		}
	}
	return ratios
}

func evaluatePaidAccountQuota(
	acc PaidQuotaAccountInput,
	series []QuotaHistorySample,
	sessAcc *paidAccountSessionAcc,
	shares map[int64]float64,
	margins map[int64]float64,
) apiv3.UsagePaidQuotaEstimate {
	win, scope, _, ok := PrimaryQuotaWindowForProvider(acc.Provider)
	if len(series) > 0 {
		if s := strings.ToLower(strings.TrimSpace(series[0].Scope)); s != "" {
			scope = s
		}
		if w := NormalizeQuotaWindow(series[0].Window); w != "" {
			win = w
		}
	} else if !ok {
		win = ""
	}
	est := apiv3.UsagePaidQuotaEstimate{
		ToolAccountID: acc.AccountID,
		AccountLabel:  acc.Label,
		Provider:      acc.Provider,
		Scope:         scope,
		Window:        win,
		Status:        apiv3.QuotaEstimateInsufficientGauge,
		GaugeReadings: len(series),
	}
	if sessAcc != nil && sessAcc.sumW > 0 {
		est.SessionMeasures = len(sessAcc.sessions)
		est.UnpricedShare = round4(sessAcc.unpricedW / sessAcc.sumW)
		est.UnsplitShare = round4(sessAcc.unsplitW / sessAcc.sumW)
	}
	if len(series) < 2 {
		return est
	}
	step := gaugeResolutionStep(series)
	delta := ComputePositiveQuotaDelta(series)
	est.GaugeStepPct = &step
	est.GaugeDeltaPct = &delta
	if sessAcc == nil || sessAcc.sumW <= 0 {
		est.Status = apiv3.QuotaEstimateNoSessionMeasures
		return est
	}
	ratios := collectCalibrationRatios(series, sessAcc.minutes)
	est.MeasureCount = len(ratios)
	var shareSum float64
	for sid, w := range sessAcc.sessions {
		sh := Round2(delta * w / sessAcc.sumW)
		shares[sid] = sh
		shareSum += sh
	}
	estVal := Round2(shareSum)
	est.EstimatedSharePct = &estVal
	if len(ratios) < minEmpiricalMarginMeasures {
		est.Status = apiv3.QuotaEstimateInsufficientGauge
		return est
	}
	margin := EmpiricalRatioSpreadMargin(ratios, sessAcc.sumW, step)
	est.ErrorMarginPct = &margin
	est.Status = apiv3.QuotaEstimateMeasured
	for sid, w := range sessAcc.sessions {
		margins[sid] = Round2(margin * w / sessAcc.sumW)
	}
	return est
}
