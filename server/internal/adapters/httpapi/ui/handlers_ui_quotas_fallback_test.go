package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestEnrichQuotaAccountsLegacyUsageFallback(t *testing.T) {
	t.Parallel()
	subscription := domain.ToolAccountType(domain.AccountTypeSubscription)
	api := domain.ToolAccountType(domain.AccountTypeAPI)
	legacy := httpx.OwnerAccountUsageSummary{ByProvider: map[string]httpx.AccountUsageSummary{
		"google": {
			Last24h: httpx.AccountUsageBucket{Tokens: 500, Sessions: 3},
			Last7d:  httpx.AccountUsageBucket{Tokens: 900, Sessions: 5},
			Daily7d: [7]int64{900},
		},
	}}
	account := func(id int64, kind domain.ToolAccountType) quotaAccount {
		return quotaAccount{provider: "google", entry: &quotaAccountItem{ID: id, Type: kind}}
	}

	for name, tc := range map[string]struct {
		accounts []quotaAccount
		want     []int64
	}{
		"sole subscription":        {[]quotaAccount{account(1, subscription)}, []int64{900}},
		"sole API account":         {[]quotaAccount{account(2, api)}, []int64{0}},
		"subscription and API key": {[]quotaAccount{account(1, subscription), account(2, api)}, []int64{0, 0}},
	} {
		got := (&Handler{}).assembleQuotaAccounts(context.Background(), 1, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
			tc.accounts, nil, nil, legacy, nil, nil)
		for i, want := range tc.want {
			u7, u24 := got[i].Usage7d, got[i].Usage24h
			if u7.Tokens != want || u7.Daily[0] != want || (want == 0 && (u24.Tokens != 0 || u24.Sessions != 0 || u7.Sessions != 0)) {
				t.Fatalf("%s: account %d usage_7d = %+v, usage_24h = %+v, want %d tokens", name, got[i].ID, u7, u24, want)
			}
		}
	}
}
