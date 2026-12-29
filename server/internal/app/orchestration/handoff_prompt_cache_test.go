package orchestration

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func relayPromptCache(t *testing.T, harness *wakeTestHarness, request string) apiv3.SpawnParameters {
	t.Helper()
	prep, err := harness.svc.prepareHandoffLaunch(harness.ctx, harness.sess, RequestHandoffInput{
		Level: "advanced", PromptCacheTTL: request, UnknownRank: domain.StandardRank,
	})
	if err != nil {
		t.Fatalf("prepare handoff: %v", err)
	}
	var params apiv3.SpawnParameters
	applyHandoffOptionalParams(&params, prep, 0)
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	harness.repo.spawn = &domain.Action{Parameters: raw, Depth: 1}
	return params
}

func TestHandoffPromptCacheFollowsItsOrigin(t *testing.T) {
	session, subscription := apiv3.PromptCacheOriginSession, apiv3.PromptCacheOriginSubscription
	for _, scenario := range []struct {
		name    string
		origin  apiv3.PromptCacheOrigin
		current domain.CacheWriteTTL
		request string
		relays  int
		want    string
		wanted  apiv3.PromptCacheOrigin
	}{
		{"subscription cleared to tool default", subscription, "", "", 1, "", ""},
		{"other subscription with its own value", subscription, domain.CacheWriteTTL1h, "", 1, "1h", subscription},
		{"session choice survives two handoffs", session, domain.CacheWriteTTL1h, "", 2, "5m", session},
		{"default clears the session choice", session, domain.CacheWriteTTL1h, "default", 1, "", ""},
		{"explicit request is a session choice", subscription, "", "1h", 2, "1h", session},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
			harness.setQuotas(10, 85)
			harness.repo.toolAccounts[0].PromptCacheTTL = scenario.current
			harness.repo.spawn = launchedAs(t, map[string]any{"prompt_cache_ttl": "5m", "prompt_cache_origin": scenario.origin})

			got := relayPromptCache(t, harness, scenario.request)
			for range scenario.relays - 1 {
				got = relayPromptCache(t, harness, "")
			}
			if got.PromptCacheTTL != scenario.want || got.PromptCacheOrigin != scenario.wanted {
				t.Fatalf("successor = (%q, %q), want (%q, %q)", got.PromptCacheTTL, got.PromptCacheOrigin, scenario.want, scenario.wanted)
			}
		})
	}
}
