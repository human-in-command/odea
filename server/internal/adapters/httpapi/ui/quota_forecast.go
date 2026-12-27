package ui

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// The history a quota forecast learns from, and the part of it served for the drawing. A
// window longer than a week learns from more than a month, and is drawn from its start.
const (
	quotaForecastHistory = 21 * 24 * time.Hour
	quotaMonthHistory    = 35 * 24 * time.Hour
	quotaForecastDrawn   = 7 * 24 * time.Hour
)

type quotaSeriesKey struct {
	accountID     int64
	scope, window string
}

// quotaSeries is the history of a quota window, and the stretches without any measure.
type quotaSeries struct {
	readings []domain.QuotaReading
	gaps     [][2]time.Time
}

// handleUIQuotasForecast serves GET /api/v3/ui/quotas/forecast: for each quota window of
// the caller, its recent readings and where it is heading before its reset. `forecast` is
// null when the history is too short to say; `starts_at` is the start of the running period
// of a window longer than a week, null for the others.
func (h *Handler) handleUIQuotasForecast(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/quotas/forecast", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		now := h.deps.Clock.Now().UTC()
		out := make([]quotasForecastItem, 0)
		if h.deps.UI != nil {
			series, err := h.loadQuotaSeries(r.Context(), actor.UserID, now.Add(-quotaMonthHistory))
			if err != nil {
				httpx.WriteError(w, r, h.deps.Logger, err)
				return
			}
			keys := make([]quotaSeriesKey, 0, len(series))
			for k := range series {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool {
				a, b := keys[i], keys[j]
				if a.accountID != b.accountID {
					return a.accountID < b.accountID
				}
				if a.scope != b.scope {
					return a.scope < b.scope
				}
				return a.window < b.window
			})
			for _, k := range keys {
				readings, gaps := series[k].readings, series[k].gaps
				drawn := now.Add(-quotaForecastDrawn)
				var forecast *domain.QuotaForecast
				start := domain.QuotaMonthStart(k.window, readings)
				if start != nil {
					drawn = *start
					forecast = domain.ForecastMonth(readings, now)
					readings = domain.QuotaPeriodReadings(readings)
				} else {
					readings = quotaReadingsSince(readings, now.Add(-quotaForecastHistory))
					forecast = domain.ForecastQuota(readings, now)
				}
				out = append(out, quotasForecastItem{
					ToolAccountID: k.accountID,
					Scope:         k.scope,
					Window:        k.window,
					StartsAt:      httpx.NullableTimeStr(start),
					Readings:      quotaReadingsJSON(quotaReadingsSince(readings, drawn)),
					Gaps:          quotaGapsJSON(gaps, drawn),
					Forecast:      quotaForecastJSON(forecast),
				})
			}
		}
		httpx.WriteJSON(w, http.StatusOK, quotasForecastResponse{Now: now.Format(time.RFC3339Nano), Quotas: out})
	})
}

// loadQuotaSeries reads the history of every quota window, only where it moves: the middle
// readings of a flat stretch say nothing more than its two ends. The two ends of a stretch
// without any measure are kept too: a flat line and no line at all are not the same.
func (h *Handler) loadQuotaSeries(ctx context.Context, userID int64, since time.Time) (map[quotaSeriesKey]quotaSeries, error) {
	rows, err := h.deps.UI.ListUIQuotaForecastSeries(ctx, userID, since)
	if err != nil {
		return nil, err
	}
	out := make(map[quotaSeriesKey]quotaSeries)
	for _, row := range rows {
		k := quotaSeriesKey{
			accountID: row.ToolAccountID,
			scope:     strings.ToLower(strings.TrimSpace(row.Scope)),
			window:    row.WindowName,
		}
		s := out[k]
		s.readings = append(s.readings, domain.QuotaReading{At: row.MeasuredAt.UTC(), Utilization: row.Utilization, ResetsAt: row.ResetsAt})
		if row.MeasuredBefore != nil && row.MeasuredAt.Sub(*row.MeasuredBefore) > domain.QuotaStaleAfter {
			s.gaps = append(s.gaps, [2]time.Time{row.MeasuredBefore.UTC(), row.MeasuredAt.UTC()})
		}
		out[k] = s
	}
	return out, nil
}

func quotaReadingsSince(readings []domain.QuotaReading, since time.Time) []domain.QuotaReading {
	first := sort.Search(len(readings), func(i int) bool { return !readings[i].At.Before(since) })
	return readings[first:]
}

func quotaReadingsJSON(readings []domain.QuotaReading) []quotaReadingPoint {
	out := make([]quotaReadingPoint, 0, len(readings))
	for _, m := range readings {
		out = append(out, quotaReadingPoint{At: m.At.Unix(), Utilization: m.Utilization})
	}
	return out
}

func quotaGapsJSON(gaps [][2]time.Time, since time.Time) [][2]int64 {
	out := make([][2]int64, 0, len(gaps))
	for _, g := range gaps {
		if g[1].After(since) {
			out = append(out, [2]int64{g[0].Unix(), g[1].Unix()})
		}
	}
	return out
}

func quotaForecastJSON(f *domain.QuotaForecast) *quotaForecast {
	if f == nil {
		return nil
	}
	round := func(v float64) float64 { return math.Round(v*10) / 10 }
	points := make([]quotaForecastPoint, 0, len(f.Points))
	for _, p := range f.Points {
		points = append(points, quotaForecastPoint{At: p.At.Unix(), Low: round(p.Low), Mid: round(p.Mid), High: round(p.High)})
	}
	return &quotaForecast{
		Verdict:      domain.QuotaForecastVerdict(f.Verdict),
		FullAt:       httpx.NullableTimeStr(f.FullAt),
		FullEarliest: httpx.NullableTimeStr(f.FullEarliest),
		FullLatest:   httpx.NullableTimeStr(f.FullLatest),
		RecentPace:   round(f.RecentPace),
		UsualPace:    round(f.UsualPace),
		Points:       points,
	}
}
