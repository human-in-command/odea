package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func TestOverviewSessionCacheLifetimeIsOwnersOnly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	plan := uiports.UIOverviewSessionRow{OwnerUserID: 7, AccountProvider: "anthropic", AccountType: domain.ToolAccountTypeSubscription, LastSeenAt: now}
	usual, measured, foreign := plan, plan, plan
	usual.ID, usual.Code = 1, "c1"
	measured.ID, measured.Code, measured.LastCacheWrite5m = 2, "c2", 10
	foreign.ID, foreign.Code, foreign.OwnerUserID = 3, "c3", 9
	sList, sids := overviewSessRowsFromPort([]uiports.UIOverviewSessionRow{usual, measured, foreign})
	listening, busy, silent := 0, 0, 0
	build := (&Handler{}).newOverviewSessionBuildFromBundle(t.Context(), domain.Actor{UserID: 7}, overviewSharingData{}, now,
		nil, nil, 0, &listening, &busy, &silent, uiports.UIOverviewSessionsBundle{Loaded: true}, sList, sids, map[string]string{})

	for index, want := range []struct {
		origin  apiv3.CacheLifetimeOrigin
		minutes int
	}{{apiv3.CacheLifetimeUsual, 60}, {apiv3.CacheLifetimeMeasured, 5}} {
		got := build.buildOverviewSessionEntry(sList[index]).CacheLifetime
		if got == nil || got.Lifetime == nil || got.Origin != want.origin || got.Lifetime.Minutes != want.minutes {
			t.Fatalf("session %d cache_lifetime = %+v, want %s %d", index+1, got, want.origin, want.minutes)
		}
	}
	if got := build.buildOverviewSessionEntry(sList[2]).CacheLifetime; got != nil {
		t.Fatalf("foreign session cache_lifetime = %+v, want none", got)
	}
}
