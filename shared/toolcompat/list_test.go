package toolcompat

import (
	"fmt"
	"testing"
)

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
	if got := Since("claude-code", FeatureMessaging); got != "2.1.224" {
		t.Errorf("Since(claude-code) = %q", got)
	}
}

func TestUpdateWithinATestedMajorIsNotANewMajor(t *testing.T) {
	for tool, line := range list {
		tested, err := ParseVersion(line.Tested.Max)
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		later := fmt.Sprintf("%d.%d.%d", tested.Major, tested.Minor+1000, tested.Patch)
		if NewMajor(tool, later) {
			t.Errorf("%s %s is taken for a new major", tool, later)
		}
		next := fmt.Sprintf("%d.0.0", tested.Major+1)
		if NewMajor(tool, next) == line.SingleMajor {
			t.Errorf("%s %s: new major = %v", tool, next, !line.SingleMajor)
		}
	}
}

func TestMajor(t *testing.T) {
	cases := []struct{ tool, version, want string }{
		{"codex", "0.200.0", "0"},
		{"opencode", "1.19.6", "1"},
		{"opencode", "2.7.0", "2"},
		{"opencode", "3.0.0", "3"},
		{"cursor-agent", "2027.1.1", "all"},
		{"opencode", "dev", ""},
		{"unlisted", "1.0.0", ""},
	}
	for _, tc := range cases {
		if got := Major(tc.tool, tc.version); got != tc.want {
			t.Errorf("Major(%s, %s) = %q, want %q", tc.tool, tc.version, got, tc.want)
		}
	}
	if NewMajor("opencode", "1.19.6") || NewMajor("opencode", "2.7.0") {
		t.Error("opencode 1.x and 2.x must both be known majors")
	}
	if !NewMajor("opencode", "3.0.0") {
		t.Error("opencode 3.x must stay an untested major")
	}
}
