package domain

import (
	"math"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	quotaLevelWarmFrom = 70.0
	quotaLevelWarnFrom = 85.0
)

func QuotaLevelOf(share *float64) *apiv3.QuotaLevel {
	if share == nil || math.IsNaN(*share) || math.IsInf(*share, 0) {
		return nil
	}
	shown := math.Round(*share*10) / 10
	level := apiv3.QuotaLevelOpen
	switch {
	case shown >= WallThreshold:
		level = apiv3.QuotaLevelBlocked
	case shown >= quotaLevelWarnFrom:
		level = apiv3.QuotaLevelWarn
	case shown >= quotaLevelWarmFrom:
		level = apiv3.QuotaLevelWarm
	}
	return &level
}

func QuotaOutdated(measuredAt, now time.Time) bool {
	return !measuredAt.IsZero() && now.Sub(measuredAt) > QuotaStaleAfter
}

func IsAmountWindow(window string) bool {
	low := strings.ToLower(strings.TrimSpace(window))
	return strings.HasPrefix(low, "solde") || strings.HasPrefix(low, "balance")
}

func QuotaShare(window string, utilization *float64) *float64 {
	if IsAmountWindow(window) {
		return nil
	}
	return utilization
}
