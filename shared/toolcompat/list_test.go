package toolcompat

import "testing"

func TestListVersionsParse(t *testing.T) {
	for tool, line := range list {
		bounds := []string{line.Tested.Min, line.Tested.Max}
		for _, u := range line.Unavailable {
			bounds = append(bounds, u.Below)
			if u.Feature != FeatureMessaging && u.Feature != FeatureBuiltinModels {
				t.Errorf("%s: unknown feature %q", tool, u.Feature)
			}
		}
		for _, v := range bounds {
			if _, err := ParseVersion(v); err != nil {
				t.Errorf("%s: %q: %v", tool, v, err)
			}
		}
	}
}

func TestSince(t *testing.T) {
	if got := Since("vibe", FeatureBuiltinModels); got != "3.1.5" {
		t.Errorf("Since(vibe) = %q", got)
	}
	if got := Since("vibe", FeatureMessaging); got != "" {
		t.Errorf("Since without line = %q", got)
	}
}
