package domain

import (
	"testing"
	"testing/fstest"

	"odea/shared/apiv3"
)

const cacheTestSource = `"source": "https://example.com/cache"`

func cacheTestCatalog(t *testing.T, providerCache string) (*ModelCatalog, []error) {
	t.Helper()
	return LoadModelCatalogFromFS(fstest.MapFS{
		"catalog/providers.json": &fstest.MapFile{Data: []byte(`{"schema_version": 1, "providers": {
			"maker": {"display_name": "Maker", "prompt_cache": ` + providerCache + `}}}`)},
		"catalog/tools.json": &fstest.MapFile{Data: []byte(`{"schema_version": 1, "tools": {
			"asker": {"display_name": "Asker", "prompt_cache": {"choices": ["5m", "1h"], ` + cacheTestSource + `}},
			"mute": {"display_name": "Mute"}}}`)},
	})
}

func TestSessionCacheLifetime(t *testing.T) {
	t.Parallel()

	cat, problems := cacheTestCatalog(t, `{
		"subscription": {"set_by": "client", "choices": ["1h"], "usual": {"precision": "fixed", "minutes": 60}, `+cacheTestSource+`},
		"api": {"set_by": "client", "choices": ["5m", "1h"], "usual": {"precision": "approximate", "minutes": 5, "cold_after_minutes": 10}, `+cacheTestSource+`}}`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	session := func(change func(*CacheLifetimeInput)) CacheLifetimeInput {
		input := CacheLifetimeInput{Tool: "asker", Provider: "maker", Access: ToolAccountTypeSubscription}
		change(&input)
		return input
	}
	cases := []struct {
		name    string
		input   CacheLifetimeInput
		origin  apiv3.CacheLifetimeOrigin
		minutes int
		cold    int
	}{
		{"usual on a plan", session(func(*CacheLifetimeInput) {}), apiv3.CacheLifetimeUsual, 60, 0},
		{"usual with a key", session(func(in *CacheLifetimeInput) { in.Access = ToolAccountTypeAPI }), apiv3.CacheLifetimeUsual, 5, 10},
		{"requested", session(func(in *CacheLifetimeInput) { in.Access, in.Requested = ToolAccountTypeAPI, CacheWriteTTL1h }), apiv3.CacheLifetimeRequested, 60, 0},
		{"request the provider refuses", session(func(in *CacheLifetimeInput) { in.Requested = CacheWriteTTL5m }), apiv3.CacheLifetimeUsual, 60, 0},
		{"request the tool cannot make", session(func(in *CacheLifetimeInput) { in.Tool, in.Requested = "mute", CacheWriteTTL1h }), apiv3.CacheLifetimeUsual, 60, 0},
		{"measured beats requested", session(func(in *CacheLifetimeInput) { in.Requested, in.LastWrite5m = CacheWriteTTL1h, 10 }), apiv3.CacheLifetimeMeasured, 5, 0},
		{"mixed writes", session(func(in *CacheLifetimeInput) { in.LastWrite5m, in.LastWrite1h = 10, 1 }), apiv3.CacheLifetimeMeasured, 60, 0},
		{"measured without an account", CacheLifetimeInput{LastWrite5m: 1}, apiv3.CacheLifetimeMeasured, 5, 0},
		{"access without a sheet", session(func(in *CacheLifetimeInput) { in.Access = ToolAccountTypeLocal }), apiv3.CacheLifetimeUnknown, 0, 0},
		{"provider without a sheet", session(func(in *CacheLifetimeInput) { in.Provider = "other" }), apiv3.CacheLifetimeUnknown, 0, 0},
		{"no account", CacheLifetimeInput{Tool: "asker"}, apiv3.CacheLifetimeUnknown, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := cat.SessionCacheLifetime(tc.input)
			var minutes, cold int
			if got.Lifetime != nil {
				minutes, cold = got.Lifetime.Minutes, got.Lifetime.ColdAfterMinutes
			}
			if got.Origin != tc.origin || minutes != tc.minutes || cold != tc.cold {
				t.Fatalf("got %s %d/%d, want %s %d/%d", got.Origin, minutes, cold, tc.origin, tc.minutes, tc.cold)
			}
		})
	}
}

func TestProviderPromptCacheValidation(t *testing.T) {
	t.Parallel()

	const src = cacheTestSource
	cases := []struct {
		name    string
		cache   string
		refused bool
	}{
		{name: "setter alone", cache: `{"api": {"set_by": "provider"}}`},
		{name: "approximate", cache: `{"api": {"usual": {"precision": "approximate", "minutes": 30, "cold_after_minutes": 75}, ` + src + `}}`},
		{name: "unknown access", cache: `{"plan": {"set_by": "provider"}}`, refused: true},
		{name: "unknown setter", cache: `{"api": {"set_by": "tool"}}`, refused: true},
		{name: "choice off the list", cache: `{"api": {"set_by": "client", "choices": ["2h"], ` + src + `}}`, refused: true},
		{name: "choices set by the provider", cache: `{"api": {"set_by": "provider", "choices": ["5m"], ` + src + `}}`, refused: true},
		{name: "unknown precision", cache: `{"api": {"usual": {"precision": "lru", "minutes": 5}, ` + src + `}}`, refused: true},
		{name: "no minutes", cache: `{"api": {"usual": {"precision": "fixed"}, ` + src + `}}`, refused: true},
		{name: "cold after on a fixed one", cache: `{"api": {"usual": {"precision": "fixed", "minutes": 5, "cold_after_minutes": 9}, ` + src + `}}`, refused: true},
		{name: "cold before warm ends", cache: `{"api": {"usual": {"precision": "approximate", "minutes": 30, "cold_after_minutes": 9}, ` + src + `}}`, refused: true},
		{name: "lifetime without source", cache: `{"api": {"usual": {"precision": "fixed", "minutes": 5}}}`, refused: true},
		{name: "past limit without source", cache: `{"api": {"past_limit": {"precision": "fixed", "minutes": 5}}}`, refused: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, problems := cacheTestCatalog(t, tc.cache)
			if refused := len(problems) > 0; refused != tc.refused {
				t.Fatalf("refused=%v problems=%v", refused, problems)
			}
		})
	}
}
