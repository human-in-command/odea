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
	plan := uiports.UIOverviewSessionRow{OwnerUserID: 7, AgentType: "claude-code", AccountProvider: "anthropic", AccountType: domain.ToolAccountTypeSubscription, LastSeenAt: now}
	usual, measured, mismatch, foreign := plan, plan, plan, plan
	usual.ID, usual.Code = 1, "c1"
	measured.ID, measured.Code, measured.LastCacheWrite5m = 2, "c2", 10
	mismatch.ID, mismatch.Code, mismatch.PromptCacheTTL, mismatch.LastCacheWrite5m = 4, "c4", domain.CacheWriteTTL1h, 10
	foreign.ID, foreign.Code, foreign.OwnerUserID = 3, "c3", 9
	sList, sids := overviewSessRowsFromPort([]uiports.UIOverviewSessionRow{usual, measured, mismatch, foreign})
	listening, busy, silent := 0, 0, 0
	build := (&Handler{}).newOverviewSessionBuildFromBundle(t.Context(), domain.Actor{UserID: 7}, overviewSharingData{}, now,
		nil, nil, 0, &listening, &busy, &silent, uiports.UIOverviewSessionsBundle{Loaded: true}, sList, sids, map[string]string{})

	for index, want := range []struct {
		origin    apiv3.CacheLifetimeOrigin
		minutes   int
		requested int
	}{{apiv3.CacheLifetimeUsual, 60, 0}, {apiv3.CacheLifetimeMeasured, 5, 0}, {apiv3.CacheLifetimeMeasured, 5, 60}} {
		got := build.buildOverviewSessionEntry(sList[index]).CacheLifetime
		var gotReq int
		if got != nil && got.Requested != nil {
			gotReq = got.Requested.Minutes
		}
		if got == nil || got.Lifetime == nil || got.Origin != want.origin || got.Lifetime.Minutes != want.minutes || gotReq != want.requested {
			t.Fatalf("session %d cache_lifetime = %+v, want %s %d req=%d", index+1, got, want.origin, want.minutes, want.requested)
		}
	}
	if got := build.buildOverviewSessionEntry(sList[3]).CacheLifetime; got != nil {
		t.Fatalf("foreign session cache_lifetime = %+v, want none", got)
	}
}
