package session

import "testing"

func TestScopeUsageQuotaSharesDropsWholeWindowSharesUnderSlice(t *testing.T) {
	whole := map[int64]float64{7: 12.5}
	if got := scopeUsageQuotaShares(whole, true); len(got) != 0 {
		t.Fatalf("sliced response kept whole-window shares: %v", got)
	}
	if got := scopeUsageQuotaShares(whole, false); got[7] != 12.5 {
		t.Fatalf("unsliced response lost its whole-window shares: %v", got)
	}
}
