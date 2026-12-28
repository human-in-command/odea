package orchestration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestParseLevelBasicSlugAndModelRankMax(t *testing.T) {
	rank, ref := domain.ParseLevel("basic")
	if ref != nil || rank != domain.BasicRank {
		t.Fatalf("ParseLevel(basic) = (%d, %v), want (%d, nil)", rank, ref, domain.BasicRank)
	}
	if _, legacyRef := domain.ParseLevel("helper"); legacyRef == nil || legacyRef.Status != 422 {
		t.Fatalf("ParseLevel(helper) must be rejected with 422, got %v", legacyRef)
	}

	if got := domain.ModelRank("claude-code", "claude-fable-5-2"); got != domain.MaxRank {
		t.Fatalf("ModelRank(claude-fable-5-2) = %d, want %d", got, domain.MaxRank)
	}
	if got := domain.ModelRank("", "claude-fable-5-2-20261001"); got != domain.MaxRank {
		t.Fatalf("ModelRank(claude-fable-5-2-20261001) = %d, want %d", got, domain.MaxRank)
	}

	agentActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 10}
	if ref := domain.CheckLevelPermission(agentActor, domain.ModelRank("claude-code", "claude-fable-5-2"), nil, time.Now()); ref == nil || ref.Status != 409 || ref.Code != domain.CodeHumanApprovalRequired {
		t.Fatalf("expected agent requesting claude-fable-5-2 without approval to get 409 %s, got %v", domain.CodeHumanApprovalRequired, ref)
	}
}

func TestNormalizeReconnectKnownFrenchAliases(t *testing.T) {
	cases := map[string]string{
		"rc_1:demande": "rc_1:request",
		"rc_1:lien":    "rc_1:link",
		"rc_1:fait":    "rc_1:done",
		"rc_1:echoue":  "rc_1:failed",
		"rc_1:annule":  "rc_1:cancelled",
		"rc_1:expire":  "rc_1:expired",
		"rc_1:request": "rc_1:request",
		"":             "",
	}
	for in, want := range cases {
		if got := normalizeReconnectKnown(in); got != want {
			t.Errorf("normalizeReconnectKnown(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveLaunchRepositoryNestedAndConfirmedChoices(t *testing.T) {
	instID := int64(10)
	installations := []domain.Installation{
		{
			ID:           instID,
			MachineID:    2,
			Tool:         "gemini",
			Capabilities: []byte(`{"repositories":[{"name":"forge-local","path":"/home/dev/projects/infra/forge-local","source":"session"},{"name":"Web_Portal","path":"/home/dev/projects/pro/web_portal","source":"session"}]}`),
		},
	}
	choices := []domain.InventoryChoice{
		{MachineID: 2, Kind: "repository", Key: "/home/dev/projects/infra/forge-local", State: "confirmed"},
		{MachineID: 2, Kind: "repository", Key: "/home/dev/projects/infra/unlisted-repo", State: "confirmed"},
		{MachineID: 2, Kind: "repository", Key: "/home/dev/projects/infra/excluded-repo", State: "excluded"},
	}

	// Exact declared name.
	if repo, cwd := resolveLaunchRepository("forge-local", installations, &instID, choices); repo != "forge-local" || cwd != "" {
		t.Fatalf("exact name: got (%q, %q), want (forge-local, \"\")", repo, cwd)
	}
	// Case and dash/underscore tolerance.
	if repo, cwd := resolveLaunchRepository("web-portal", installations, &instID, choices); repo != "Web_Portal" || cwd != "" {
		t.Fatalf("normalized name: got (%q, %q), want (Web_Portal, \"\")", repo, cwd)
	}
	// Nested relative suffix matching a declared repository path.
	if repo, cwd := resolveLaunchRepository("infra/forge-local", installations, &instID, choices); repo != "forge-local" || cwd != "" {
		t.Fatalf("nested suffix declared: got (%q, %q), want (forge-local, \"\")", repo, cwd)
	}
	// Full path matching a declared repository.
	if repo, cwd := resolveLaunchRepository("/home/dev/projects/infra/forge-local", installations, &instID, choices); repo != "forge-local" || cwd != "" {
		t.Fatalf("full path declared: got (%q, %q), want (forge-local, \"\")", repo, cwd)
	}
	// Nested suffix matching a confirmed inventory_choice not yet declared by connector.
	if repo, cwd := resolveLaunchRepository("infra/unlisted-repo", installations, &instID, choices); repo != "" || cwd != "/home/dev/projects/infra/unlisted-repo" {
		t.Fatalf("nested suffix confirmed choice: got (%q, %q), want (\"\", /home/dev/projects/infra/unlisted-repo)", repo, cwd)
	}
	// Excluded inventory_choice is NOT resolved to folder.
	if repo, cwd := resolveLaunchRepository("infra/excluded-repo", installations, &instID, choices); repo != "infra/excluded-repo" || cwd != "" {
		t.Fatalf("excluded choice: got (%q, %q), want (infra/excluded-repo, \"\")", repo, cwd)
	}
}

func TestMergeConfirmedRepositoryFolders(t *testing.T) {
	sessionFolders := []string{"/home/dev/projects/app-a", "/home/dev/projects/infra/forge-local"}
	choices := []domain.InventoryChoice{
		{Kind: "repository", Key: "/home/dev/projects/infra/forge-local", State: "confirmed"},
		{Kind: "repository", Key: "/home/dev/projects/infra/new-repo", State: "confirmed"},
		{Kind: "repository", Key: "/home/dev/projects/infra/ignored", State: "excluded"},
		{Kind: "root", Key: "/home/dev", State: "confirmed"},
	}
	got := mergeConfirmedRepositoryFolders(sessionFolders, choices)
	want := []string{
		"/home/dev/projects/app-a",
		"/home/dev/projects/infra/forge-local",
		"/home/dev/projects/infra/new-repo",
	}
	if len(got) != len(want) {
		t.Fatalf("mergeConfirmedRepositoryFolders len = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mergeConfirmedRepositoryFolders[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNormalizeToolAliasAndSpawnFailureFormatting(t *testing.T) {
	aliasCases := map[string]string{
		"claude":      "claude-code",
		"CLAUDE":      "claude-code",
		"claude_code": "claude-code",
		"cursor":      "cursor-agent",
		"gemini-cli":  "gemini",
		"codex-cli":   "codex",
		"claude-code": "claude-code",
		"custom-tool": "custom-tool",
		"  ":          "",
	}
	for in, want := range aliasCases {
		if got := domain.NormalizeToolAlias(in); got != want {
			t.Errorf("NormalizeToolAlias(%q) = %q, want %q", in, got, want)
		}
	}

	if got := domain.ProviderOfTool("claude"); got != "anthropic" {
		t.Errorf("ProviderOfTool(claude) = %q, want anthropic", got)
	}
	if got := domain.ProviderOfTool("gemini-cli"); got != "google" {
		t.Errorf("ProviderOfTool(gemini-cli) = %q, want google", got)
	}

	reason := extractActionFailureReason(
		ActionResultInput{Detail: "tool not installed", Error: "exit 1"},
		actionResultPayload{"detail": json.RawMessage(`"tool not installed"`), "error": json.RawMessage(`"exit 1"`)},
	)
	if reason != "tool not installed (exit 1)" {
		t.Fatalf("extractActionFailureReason = %q, want %q", reason, "tool not installed (exit 1)")
	}

	act := domain.Action{
		ID:         42,
		State:      domain.ActionStateFailed,
		Parameters: []byte(`{"tool":"claude-code","machine":"worker-host","role":"reviewer"}`),
	}
	content, failure := formatSpawnFailureMessage(act, "binary missing", "")
	_, evData, err := domain.EncodeEventFields(failure)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	wantContent := "Session launch failed (action #42, claude-code on worker-host, role: reviewer): binary missing"
	if content != wantContent {
		t.Fatalf("formatSpawnFailureMessage content = %q, want %q", content, wantContent)
	}
	var ev map[string]any
	if err := json.Unmarshal(evData, &ev); err != nil {
		t.Fatalf("unmarshal event_data: %v", err)
	}
	if _, ok := ev["reason_code"]; ok {
		t.Fatalf("no reason_code without a code: %v", ev)
	}
	_, failure = formatSpawnFailureMessage(act, "tool excluded", "tool_excluded")
	_, evData, _ = domain.EncodeEventFields(failure)
	_ = json.Unmarshal(evData, &ev)
	if got := ev["reason_code"]; got != "tool_excluded" {
		t.Fatalf("reason_code = %v, want tool_excluded", got)
	}
	if got := extractActionReasonCode(actionResultPayload{"reason_code": json.RawMessage(`"tool_to_confirm"`)}); got != "tool_to_confirm" {
		t.Fatalf("extractActionReasonCode = %q, want tool_to_confirm", got)
	}
	if got := extractActionReasonCode(actionResultPayload{"reason_code": json.RawMessage(`"not a code"`)}); got != "" {
		t.Fatalf("extractActionReasonCode = %q, want empty for an unknown code", got)
	}
}

// The refusal event carries the structured facts (repository, exhausted
// account) the interface writes its translated sentence from (#1039), and
// never identifiers like machine_id/key.
func TestFormatSpawnRefusalMessageCarriesRefusalDetails(t *testing.T) {
	details := apiv3.LaunchRefusalDetails{
		Repository: new("odea"), Path: new("/home/dev/odea"), MachineID: new(int64(7)), Key: new("/home/dev/odea"),
		Label: new("Anthropic Pro"), ResetsAt: new("2026-01-01T14:00:00Z"),
	}
	_, refusal := formatSpawnRefusalMessage("reviewer", "host-a", "opencode", "", "raw why",
		"repository_needs_approval", details, 55, 55)
	_, evData, err := domain.EncodeEventFields(refusal)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var ev map[string]any
	if err := json.Unmarshal(evData, &ev); err != nil {
		t.Fatalf("unmarshal event_data: %v", err)
	}
	for k, want := range map[string]any{
		"reason_code": "repository_needs_approval", "repository": "odea",
		"path": "/home/dev/odea", "label": "Anthropic Pro", "resets_at": "2026-01-01T14:00:00Z",
	} {
		if ev[k] != want {
			t.Errorf("ev[%q] = %v, want %v (ev=%v)", k, ev[k], want, ev)
		}
	}
	for _, banned := range []string{"machine_id", "key"} {
		if _, ok := ev[banned]; ok {
			t.Errorf("ev must not carry %q: %v", banned, ev)
		}
	}
}

// A launch that names a tool the owner keeps out says which tool, which
// machine, the gesture and who can do it — and carries the decision code.
func TestOwnerKeptOutRefusal(t *testing.T) {
	inst := domain.Installation{Tool: "claude-code"}
	agent := domain.Actor{Kind: domain.ActorSession}
	ref := ownerKeptOutRefusal(agent, "worker-host", inst, "detected")
	if ref.Code != apiv3.CodeToolToConfirm {
		t.Fatalf("code = %q, want tool_to_confirm", ref.Code)
	}
	for _, want := range []string{"claude-code", "worker-host", "Only the human owner", "Machines page (Use)"} {
		if !strings.Contains(ref.Why+" "+ref.WhatToDo, want) {
			t.Fatalf("missing %q in %q / %q", want, ref.Why, ref.WhatToDo)
		}
	}
	if got := refusalReasonCode(ref); got != "tool_to_confirm" {
		t.Fatalf("refusalReasonCode = %q, want tool_to_confirm", got)
	}
	human := domain.Actor{Kind: domain.ActorOperator}
	ref = ownerKeptOutRefusal(human, "worker-host", inst, "excluded")
	if ref.Code != apiv3.CodeToolExcluded {
		t.Fatalf("code = %q, want tool_excluded", ref.Code)
	}
	if ref.Status != 409 || strings.Contains(ref.WhatToDo, "Only the human owner") {
		t.Fatalf("a human is the owner: %d %q", ref.Status, ref.WhatToDo)
	}
	// The owner's choice alone keeps the tool out; a confirmed tool launches.
	inst.Capabilities = []byte(`{"state":"confirmed"}`)
	if got := ownerKeptOutState(inst, nil); got != "" {
		t.Fatalf("ownerKeptOutState(confirmed) = %q, want empty", got)
	}
	inst.Capabilities = []byte(`{"state":"excluded"}`)
	if got := ownerKeptOutState(inst, nil); got != "excluded" {
		t.Fatalf("ownerKeptOutState(excluded) = %q, want excluded", got)
	}
	remRef := ownerKeptOutRefusal(agent, "worker-host", inst, "removed")
	if remRef.Code != apiv3.CodeToolRemoved {
		t.Fatalf("code = %q, want tool_removed", remRef.Code)
	}
	if got := refusalReasonCode(remRef); got != "tool_removed" {
		t.Fatalf("refusalReasonCode(removed) = %q, want tool_removed", got)
	}
}

func TestResolveArbitrableModelsPrefixedGLMAndHydrogenRanks(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	installations := []domain.Installation{
		{
			ID:        1,
			MachineID: 1,
			Tool:      "zcode",
			Capabilities: []byte(`{"models":[
				{"id":"account:zai-individual-coding-plan/GLM-5.3"},
				{"id":"account:zai-individual-coding-plan/GLM-5.3-Flash"}
			]}`),
		},
		{
			ID:        2,
			MachineID: 1,
			Tool:      "gemini",
			Capabilities: []byte(`{"models":[
				{"id":"gemini-4-hydrogen-low"},
				{"id":"gemini-4-hydrogen-medium"}
			]}`),
		},
	}

	models := shared.ResolveArbitrableModels(installations)
	arb := domain.NewDefaultArbiter()

	// Zai is the least full -> BasicRank picks prefixed GLM-5.3-Flash cleanly
	// (its high-effort basic line comes first in the grid).
	accounts := map[string]domain.QuotaAccount{
		"zai":    {Provider: "zai", Quotas: map[string]float64{"5h": 5}, Now: now},
		"google": {Provider: "google", Quotas: map[string]float64{"5h": 60}, Now: now},
	}
	smallChoice := arb.Choose(models, accounts, domain.BasicRank, nil)
	if smallChoice == nil || smallChoice.Model.Tool != "zcode" || smallChoice.Model.ID != "account:zai-individual-coding-plan/GLM-5.3-Flash" {
		t.Fatalf("BasicRank choice = %+v, want zcode account:zai-individual-coding-plan/GLM-5.3-Flash", smallChoice)
	}

	// Google is the least full -> BasicRank picks gemini-4-hydrogen-low.
	accounts["zai"] = domain.QuotaAccount{Provider: "zai", Quotas: map[string]float64{"5h": 5}, Now: now}
	accounts["google"] = domain.QuotaAccount{Provider: "google", Quotas: map[string]float64{"5h": 1}, Now: now}
	smallGoogle := arb.Choose(models, accounts, domain.BasicRank, nil)
	if smallGoogle == nil || smallGoogle.Model.ID != "gemini-4-hydrogen-low" {
		t.Fatalf("BasicRank google choice = %+v, want gemini-4-hydrogen-low", smallGoogle)
	}

	// Even with zai 0% full and google at 50%, StandardRank selects the
	// declared GLM-5.3 (standard at high effort), so zai's empty subscription
	// beats google's hydrogen-xhigh on pace.
	accounts["zai"] = domain.QuotaAccount{Provider: "zai", Quotas: map[string]float64{"5h": 0}, Now: now}
	accounts["google"] = domain.QuotaAccount{Provider: "google", Quotas: map[string]float64{"5h": 50}, Now: now}
	agentChoice := arb.Choose(models, accounts, domain.StandardRank, nil)
	if agentChoice == nil || agentChoice.Model.ID != "account:zai-individual-coding-plan/GLM-5.3" {
		t.Fatalf("StandardRank choice = %+v, want zcode account:zai-individual-coding-plan/GLM-5.3", agentChoice)
	}
}

type fakeKVEphemeral struct {
	ports.PresenceStore
	ports.KVStore
	kv map[string][]byte
}

func (f *fakeKVEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	if f.kv == nil {
		f.kv = make(map[string][]byte)
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return nil
}

func (f *fakeKVEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	return v, ok, nil
}

func (f *fakeKVEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	if ok {
		delete(f.kv, key)
	}
	return v, ok, nil
}

func TestReconnectCodeEphemeralBacking(t *testing.T) {
	ctx := context.Background()
	shared := &fakeKVEphemeral{}

	// Two Service replicas sharing the same ephemeral store.
	orchA := &Service{ephemeral: shared}
	orchB := &Service{ephemeral: shared}

	orchA.setReconnectCode(ctx, "stream-1", "oauth-secret-123")
	got, ok := orchB.takeReconnectCode(ctx, "stream-1")
	if !ok || got != "oauth-secret-123" {
		t.Fatalf("replica B takeReconnectCode = (%q, %v), want (oauth-secret-123, true)", got, ok)
	}
	// Second take must return empty (one-shot).
	if got2, ok2 := orchA.takeReconnectCode(ctx, "stream-1"); ok2 || got2 != "" {
		t.Fatalf("second takeReconnectCode = (%q, %v), want (\"\", false)", got2, ok2)
	}

	// Clear removes pending code across replicas.
	orchA.setReconnectCode(ctx, "stream-2", "oauth-secret-456")
	orchB.clearReconnectCode(ctx, "stream-2")
	if _, ok := orchA.takeReconnectCode(ctx, "stream-2"); ok {
		t.Fatal("expected stream-2 code to be cleared")
	}

	// Nil ephemeral fallback still works locally.
	orchLocal := &Service{}
	orchLocal.setReconnectCode(ctx, "stream-local", "local-code")
	if got, ok := orchLocal.takeReconnectCode(ctx, "stream-local"); !ok || got != "local-code" {
		t.Fatalf("local fallback takeReconnectCode = (%q, %v), want (local-code, true)", got, ok)
	}
}

func TestAutoHandoffRefusalCooldown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	svc := &Service{}
	svc.recordAutoHandoffRefusal(ctx, 42, now)
	if !svc.isAutoHandoffRefusalOnCooldown(ctx, 42, now.Add(5*time.Minute)) {
		t.Fatal("expected refusal cooldown to remain active after 5 minutes")
	}
	if svc.isAutoHandoffRefusalOnCooldown(ctx, 42, now.Add(16*time.Minute)) {
		t.Fatal("expected refusal cooldown to expire after 16 minutes")
	}
}
