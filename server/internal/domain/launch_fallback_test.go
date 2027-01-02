package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestLaunchRefusalKindValidation(t *testing.T) {
	t.Parallel()
	all := AllLaunchRefusalKinds()
	if len(all) != 3 {
		t.Fatalf("AllLaunchRefusalKinds len = %d, want 3", len(all))
	}
	for _, kind := range all {
		if !kind.Valid() {
			t.Errorf("kind %q should be valid", kind)
		}
	}
	if LaunchRefusalKind("unknown").Valid() {
		t.Error("unknown kind must not be valid")
	}
}

func TestAppendAndReadTriedTools(t *testing.T) {
	t.Parallel()
	var tried []string
	tried = AppendTriedTool(tried, "Claude")
	tried = AppendTriedTool(tried, "claude-code")
	tried = AppendTriedTool(tried, "  ")
	tried = AppendTriedTool(tried, "codex")
	want := []string{"claude-code", "codex"}
	if !slices.Equal(tried, want) {
		t.Fatalf("tried = %v, want %v", tried, want)
	}
	fromParams := TriedToolsOfParams([]byte(`{"tool":"codex","tried_tools":["Claude","CODEX","gemini"]}`))
	wantParams := []string{"claude-code", "codex", "gemini"}
	if !slices.Equal(fromParams, wantParams) {
		t.Fatalf("TriedToolsOfParams = %v, want %v", fromParams, wantParams)
	}
	if got := TriedToolsOfParams([]byte(`not-json`)); len(got) != 0 {
		t.Fatalf("invalid json tried_tools = %v, want empty", got)
	}
}

func TestFilterInstallationsForTriedTools(t *testing.T) {
	t.Parallel()
	insts := []Installation{
		{ID: 1, Tool: "claude-code"},
		{ID: 2, Tool: "codex"},
		{ID: 3, Tool: "gemini"},
	}
	got := FilterInstallationsForTriedTools(insts, []string{"claude", "GEMINI"})
	if len(got) != 1 || got[0].Tool != "codex" {
		t.Fatalf("got = %+v, want [codex]", got)
	}
}

func TestFilterInstallationsForProjectApproval(t *testing.T) {
	t.Parallel()
	insts := []Installation{
		{
			ID:           1,
			Tool:         "claude-code",
			Capabilities: []byte(`{"repositories":[{"name":"app","path":"/srv/app","to_approve":true}]}`),
		},
		{
			ID:           2,
			Tool:         "codex",
			Capabilities: []byte(`{"repositories":[{"name":"app","path":"/srv/app"}]}`),
		},
	}
	trusted := []InventoryChoice{
		{Kind: string(ChoiceKindRoot), Key: "/srv", State: ChoiceStateConfirmed},
		{Kind: string(ChoiceKindTrustedRoot), Key: "/srv", State: ChoiceStateConfirmed},
	}
	got := FilterInstallationsForProjectApproval(insts, insts, "app", "", trusted)
	if len(got) != 1 || got[0].Tool != "codex" {
		t.Fatalf("got = %+v, want [codex]", got)
	}
	confirmed := append(trusted, InventoryChoice{Kind: string(ChoiceKindRepository), Key: "/srv/app", State: ChoiceStateConfirmed})
	gotAll := FilterInstallationsForProjectApproval(insts, insts, "app", "", confirmed)
	if len(gotAll) != 2 {
		t.Fatalf("confirmed got %d installations, want 2", len(gotAll))
	}
}

func TestHandoffAllowsToolFallback(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name              string
		trigger, choice   string
		toolNamed         bool
		explicitAccountID int64
		want              bool
	}{
		{"explicit tool never falls back", HandoffTriggerManual, ChoiceOdea, true, 0, false},
		{"explicit account without odea choice never falls back", HandoffTriggerManual, "", false, 9, false},
		{"odea choice falls back", HandoffTriggerManual, ChoiceOdea, false, 9, true},
		{"hibernate without explicit choice falls back", HandoffTriggerHibernate, "", false, 0, true},
		{"auto without explicit choice falls back", HandoffTriggerAuto, "", false, 0, true},
		{"manual without odea choice does not fall back", HandoffTriggerManual, "", false, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := HandoffAllowsToolFallback(tc.trigger, tc.choice, tc.toolNamed, tc.explicitAccountID); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHandoffRefusalAllowsToolFallback(t *testing.T) {
	t.Parallel()
	if HandoffRefusalAllowsToolFallback(nil) {
		t.Fatal("nil error must not allow fallback")
	}
	if HandoffRefusalAllowsToolFallback(ErrUnavailable) {
		t.Fatal("ErrUnavailable must not allow fallback")
	}
	if HandoffRefusalAllowsToolFallback(ErrOutsideLevels) {
		t.Fatal("ErrOutsideLevels must not allow fallback")
	}
	if HandoffRefusalAllowsToolFallback(errors.New("plain error")) {
		t.Fatal("non-refusal error must not allow fallback")
	}
	if HandoffRefusalAllowsToolFallback(PreFlightRequired(CodeHumanApprovalRequired, "max", "approve")) {
		t.Fatal("max-level approval refusal must not allow fallback")
	}
	if !HandoffRefusalAllowsToolFallback(Conflict(apiv3.CodeRepositoryNeedsApproval, "repo unapproved", "approve")) {
		t.Fatal("repository approval refusal should allow tool fallback")
	}
	if !HandoffRefusalAllowsToolFallback(Forbidden(apiv3.CodeRepositoryNotApproved, "repo not approved", "approve")) {
		t.Fatal("session repository refusal should allow tool fallback")
	}
}

func TestForYouBadgeIncludesLaunchRefusals(t *testing.T) {
	t.Parallel()
	got := ForYouBadge(ForYouBadgeCounts{AbandonedHandoffs: 1, LaunchRefusals: 2})
	if got != 3 {
		t.Fatalf("ForYouBadge = %d, want 3", got)
	}
}

func TestLaunchRefusalReasonHelpers(t *testing.T) {
	t.Parallel()
	ref := Conflict(apiv3.CodeRepositoryNeedsApproval, "Project /srv/app is not approved.", "Approve it.")
	if code := LaunchRefusalReasonCode(ref); code != string(apiv3.CodeRepositoryNeedsApproval) {
		t.Fatalf("code = %q, want %q", code, apiv3.CodeRepositoryNeedsApproval)
	}
	if text := LaunchRefusalReasonText(ref); text != "Project /srv/app is not approved." {
		t.Fatalf("text = %q", text)
	}
	long := strings.Repeat("a", LaunchRefusalMaxReasonRunes+50)
	bounded := BoundLaunchRefusalReason(long)
	if len([]rune(bounded)) != LaunchRefusalMaxReasonRunes || !strings.HasSuffix(bounded, "…") {
		t.Fatalf("bounded len=%d suffix=%q", len([]rune(bounded)), bounded[len(bounded)-3:])
	}
}
