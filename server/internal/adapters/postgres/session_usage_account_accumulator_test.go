package postgres

import (
	"testing"

	sessionports "odea/server/internal/ports/session"
)

func TestAccountUsageAccumulatorKeepsBoundSessionsOutOfProviderFallback(t *testing.T) {
	t.Parallel()
	res := sessionports.OwnerAccountUsageSummary{
		ByAccount:  map[int64]sessionports.AccountUsageSummary{},
		ByProvider: map[string]sessionports.AccountUsageSummary{},
	}
	bound := int64(1)
	acc := newAccountUsageAccumulator()
	acc.add(&res, accountUsageRow{accID: &bound, accProv: "google", sid: 10, inTok: 500, is24h: true})
	acc.add(&res, accountUsageRow{accProv: "google", sid: 11, inTok: 7, is24h: true})
	acc.finalize(&res)

	if got := res.ByAccount[bound].Last24h; got.Tokens != 500 || got.Sessions != 1 {
		t.Fatalf("bound account usage = %+v", got)
	}
	got := res.ByProvider["google"]
	if got.Last24h.Tokens != 7 || got.Last24h.Sessions != 1 || got.Last7d.Tokens != 7 || got.Daily7d[0] != 7 {
		t.Fatalf("provider fallback must hold legacy sessions only, got %+v", got)
	}
}
