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
		name      string
		input     CacheLifetimeInput
		origin    apiv3.CacheLifetimeOrigin
		minutes   int
		cold      int
		requested int
	}{
		{"usual on a plan", session(func(*CacheLifetimeInput) {}), apiv3.CacheLifetimeUsual, 60, 0, 0},
		{"usual with a key", session(func(in *CacheLifetimeInput) { in.Access = ToolAccountTypeAPI }), apiv3.CacheLifetimeUsual, 5, 10, 0},
		{"requested", session(func(in *CacheLifetimeInput) { in.Access, in.Requested = ToolAccountTypeAPI, CacheWriteTTL1h }), apiv3.CacheLifetimeRequested, 60, 0, 0},
		{"request the provider refuses", session(func(in *CacheLifetimeInput) { in.Requested = CacheWriteTTL5m }), apiv3.CacheLifetimeUsual, 60, 0, 0},
		{"request the tool cannot make", session(func(in *CacheLifetimeInput) { in.Tool, in.Requested = "mute", CacheWriteTTL1h }), apiv3.CacheLifetimeUsual, 60, 0, 0},
		{"measured beats requested and exposes discrepancy", session(func(in *CacheLifetimeInput) { in.Requested, in.LastWrite5m = CacheWriteTTL1h, 10 }), apiv3.CacheLifetimeMeasured, 5, 0, 60},
		{"measured matching requested omits requested", session(func(in *CacheLifetimeInput) { in.Requested, in.LastWrite1h = CacheWriteTTL1h, 10 }), apiv3.CacheLifetimeMeasured, 60, 0, 0},
		{"mixed writes", session(func(in *CacheLifetimeInput) { in.LastWrite5m, in.LastWrite1h = 10, 1 }), apiv3.CacheLifetimeMeasured, 60, 0, 0},
		{"measured without an account", CacheLifetimeInput{LastWrite5m: 1}, apiv3.CacheLifetimeMeasured, 5, 0, 0},
		{"access without a sheet", session(func(in *CacheLifetimeInput) { in.Access = ToolAccountTypeLocal }), apiv3.CacheLifetimeUnknown, 0, 0, 0},
		{"provider without a sheet", session(func(in *CacheLifetimeInput) { in.Provider = "other" }), apiv3.CacheLifetimeUnknown, 0, 0, 0},
		{"no account", CacheLifetimeInput{Tool: "asker"}, apiv3.CacheLifetimeUnknown, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := cat.SessionCacheLifetime(tc.input)
			var minutes, cold, req int
			if got.Lifetime != nil {
				minutes, cold = got.Lifetime.Minutes, got.Lifetime.ColdAfterMinutes
			}
			if got.Requested != nil {
				req = got.Requested.Minutes
			}
			if got.Origin != tc.origin || minutes != tc.minutes || cold != tc.cold || req != tc.requested {
				t.Fatalf("got %s %d/%d req=%d, want %s %d/%d req=%d", got.Origin, minutes, cold, req, tc.origin, tc.minutes, tc.cold, tc.requested)
			}
		})
	}
}

func TestPromptCacheChoiceResolution(t *testing.T) {
	t.Parallel()

	cat, problems := cacheTestCatalog(t, `{
		"subscription": {"set_by": "client", "choices": ["1h"], "usual": {"precision": "fixed", "minutes": 60}, `+cacheTestSource+`},
		"api": {"set_by": "client", "choices": ["5m", "1h"], "usual": {"precision": "fixed", "minutes": 5}, `+cacheTestSource+`}}`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}

	if got := cat.OfferedPromptCacheChoices("asker", "maker", ToolAccountTypeSubscription); len(got) != 1 || got[0] != apiv3.PromptCacheChoice1h {
		t.Fatalf("subscription offered = %v, want [1h]", got)
	}
	if got := cat.OfferedPromptCacheChoices("mute", "maker", ToolAccountTypeAPI); len(got) != 0 {
		t.Fatalf("mute tool offered = %v, want empty", got)
	}
	if got, ref := cat.CheckSubscriptionPromptCacheChoice("maker", ToolAccountTypeSubscription, "asker", nil, ""); ref != nil || got != "" {
		t.Fatalf("clear choice = (%q, %v), want empty nil", got, ref)
	}
	if got, ref := cat.CheckSubscriptionPromptCacheChoice("maker", ToolAccountTypeSubscription, "asker", nil, "1h"); ref != nil || got != CacheWriteTTL1h {
		t.Fatalf("allowed choice = (%q, %v), want 1h nil", got, ref)
	}
	if _, ref := cat.CheckSubscriptionPromptCacheChoice("maker", ToolAccountTypeSubscription, "asker", nil, "5m"); ref == nil {
		t.Fatal("expected refusal when subscription does not allow 5m")
	}
	if _, ref := cat.CheckSubscriptionPromptCacheChoice("maker", ToolAccountTypeAPI, "mute", nil, "5m"); ref == nil {
		t.Fatal("expected refusal when preferred tool cannot ask")
	}
	if _, ref := cat.CheckSubscriptionPromptCacheChoice("maker", ToolAccountTypeAPI, "asker", nil, "2h"); ref == nil {
		t.Fatal("expected refusal for invalid choice")
	}

	// Launch resolution: explicit override > account default > unset; disallowed explicit override refused.
	if got, ref := cat.ResolveLaunchPromptCacheTTL("asker", "maker", ToolAccountTypeAPI, "5m", CacheWriteTTL1h); ref != nil || got != CacheWriteTTL5m {
		t.Fatalf("launch override = (%q, %v), want 5m nil", got, ref)
	}
	if got, ref := cat.ResolveLaunchPromptCacheTTL("asker", "maker", ToolAccountTypeAPI, "", CacheWriteTTL1h); ref != nil || got != CacheWriteTTL1h {
		t.Fatalf("launch account default = (%q, %v), want 1h nil", got, ref)
	}
	if got, ref := cat.ResolveLaunchPromptCacheTTL("mute", "maker", ToolAccountTypeAPI, "", CacheWriteTTL1h); ref != nil || got != "" {
		t.Fatalf("launch account default on unsupported tool = (%q, %v), want empty nil", got, ref)
	}
	if _, ref := cat.ResolveLaunchPromptCacheTTL("mute", "maker", ToolAccountTypeAPI, "1h", ""); ref == nil {
		t.Fatal("expected refusal for explicit launch override on unsupported tool")
	}
	if _, ref := cat.ResolveLaunchPromptCacheTTL("asker", "maker", ToolAccountTypeSubscription, "5m", ""); ref == nil {
		t.Fatal("expected refusal for explicit launch override disallowed by provider access")
	}

	// Handoff resolution: explicit > default reset > session choice > account default.
	chosen := PromptCacheSelection{TTL: CacheWriteTTL5m, Origin: apiv3.PromptCacheOriginSession}
	if got, ref := cat.ResolveHandoffPromptCacheTTL("asker", "maker", ToolAccountTypeAPI, "", chosen, CacheWriteTTL1h); ref != nil || got != chosen {
		t.Fatalf("handoff keeps the session choice = (%+v, %v), want %+v", got, ref, chosen)
	}
	followed := PromptCacheSelection{TTL: CacheWriteTTL5m, Origin: apiv3.PromptCacheOriginSubscription}
	current := PromptCacheSelection{TTL: CacheWriteTTL1h, Origin: apiv3.PromptCacheOriginSubscription}
	if got, ref := cat.ResolveHandoffPromptCacheTTL("asker", "maker", ToolAccountTypeAPI, "", followed, CacheWriteTTL1h); ref != nil || got != current {
		t.Fatalf("handoff reads the current default = (%+v, %v), want %+v", got, ref, current)
	}
	none := PromptCacheSelection{}
	if got, ref := cat.ResolveHandoffPromptCacheTTL("asker", "maker", ToolAccountTypeAPI, "default", chosen, CacheWriteTTL1h); ref != nil || got != none {
		t.Fatalf("handoff default clears override = (%+v, %v), want empty nil", got, ref)
	}
	if got, ref := cat.ResolveHandoffPromptCacheTTL("mute", "maker", ToolAccountTypeAPI, "", chosen, ""); ref != nil || got != none {
		t.Fatalf("handoff drops unsupported choice on tool switch = (%+v, %v), want empty nil", got, ref)
	}
	if _, ref := cat.ResolveHandoffPromptCacheTTL("mute", "maker", ToolAccountTypeAPI, "5m", none, ""); ref == nil {
		t.Fatal("expected refusal for explicit handoff override on unsupported tool")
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
