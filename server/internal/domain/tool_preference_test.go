package domain

import "testing"

func offerOf(tool, account, id string, rank int) AvailableModel {
	return AvailableModel{ID: id, Rank: rank, Account: account, Tool: tool}
}

// Inside a (subscription, quota) slot, the tool comes before the model: preferred,
// native, default order, then grid order; a preferred tool absent at this level lets
// the next tool take over (#2740).
func TestChoosePicksTheToolOfTheSubscription(t *testing.T) {
	local := []AvailableModel{
		offerOf("dsh", "local", "box/model-a", StandardRank),
		offerOf("opencode", "local", "box/model-a", StandardRank),
		offerOf("pi", "local", "box/model-a", StandardRank),
	}
	for name, tc := range map[string]struct {
		models    []AvailableModel
		preferred map[string]string
		want      string
	}{
		"the preferred tool":                            {local, map[string]string{"local": "opencode"}, "opencode"},
		"the lightest tool without preference":          {local, nil, "pi"},
		"a preferred tool that is not there":            {local[:2], map[string]string{"local": "vibe"}, "opencode"},
		"a preferred tool with no model at this level":  {[]AvailableModel{local[0], local[1], offerOf("pi", "local", "box/model-b", BasicRank)}, map[string]string{"local": "pi"}, "opencode"},
		"a preference on another subscription":          {local, map[string]string{"xai": "dsh"}, "pi"},
		"the native tool before the order":              {[]AvailableModel{offerOf("pi", "mistral", "mistral/m", StandardRank), offerOf("vibe", "mistral", "m", StandardRank)}, nil, "vibe"},
		"preferred tool beats another tool's model":     {[]AvailableModel{offerOf("opencode", "local", "box/model-a", StandardRank), offerOf("pi", "local", "box/model-b", StandardRank)}, map[string]string{"local": "opencode"}, "opencode"},
		"default tool order beats another tool's model": {[]AvailableModel{offerOf("opencode", "local", "box/model-a", StandardRank), offerOf("pi", "local", "box/model-b", StandardRank)}, nil, "pi"},
	} {
		t.Run(name, func(t *testing.T) {
			arb := NewDefaultArbiter()
			arb.PreferredTools = tc.preferred
			got := arb.Choose(tc.models, nil, StandardRank, nil)
			if got == nil || got.Model.Tool != tc.want {
				t.Fatalf("choice %+v, want tool %q", got, tc.want)
			}
			rev := make([]AvailableModel, len(tc.models))
			for i := range tc.models {
				rev[len(tc.models)-1-i] = tc.models[i]
			}
			gotRev := arb.Choose(rev, nil, StandardRank, nil)
			if gotRev == nil || gotRev.Model.Tool != tc.want || gotRev.Model.ID != got.Model.ID {
				t.Fatalf("reversed choice %+v, want same as forward %+v", gotRev, got)
			}
		})
	}
}

func TestFallbackPicksTheToolOfTheSubscription(t *testing.T) {
	arb := NewDefaultArbiter()
	arb.PreferredTools = PreferredToolsOf([]ToolAccount{{Provider: " Local ", PreferredTool: "open-code"}})
	got := arb.Fallback([]AvailableModel{
		offerOf("dsh", "local", "box/model-a", StandardRank),
		offerOf("opencode", "local", "box/model-a", StandardRank),
	}, nil, AdvancedRank, nil)
	if got == nil || got.Model.Tool != "opencode" {
		t.Fatalf("fallback %+v, want opencode", got)
	}
}
