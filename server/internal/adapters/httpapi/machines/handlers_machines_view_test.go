package machines

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func TestCollectInstallationDeclPreservesMetadataAndKinds(t *testing.T) {
	t.Parallel()

	decl := map[string]any{
		"present": map[string]any{
			"odea/session.terminate": map[string]any{
				"via":         "claude stop",
				"reliability": "observe",
				"precision":   "verified",
				"modes":       []any{"cle", "pid"},
			},
			"odea/session.context.read": map[string]any{
				"via":         "transcript",
				"reliability": "observed",
			},
		},
		"missing": map[string]any{
			"odea/host.sessions.list":        "sessions registry missing",
			"odea/session.permission.answer": "runs in autonomous mode",
			"odea/session.compact.trigger":   "adapter x does not implement compacter()",
		},
		"missing_kinds": map[string]any{
			"odea/host.sessions.list":        "unavailable",
			"odea/session.permission.answer": "not_applicable",
			"odea/session.compact.trigger":   "unsupported",
		},
	}

	declBytes, err := json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	var declRaw map[string]json.RawMessage
	if err := json.Unmarshal(declBytes, &declRaw); err != nil {
		t.Fatal(err)
	}
	lvl, out := collectInstallationDecl("claude-code", "confirmed", declRaw, map[string]*overviewRepoAccum{})
	if lvl != 2 {
		t.Fatalf("lvl = %d, want 2", lvl)
	}
	term := out["odea/session.terminate"]
	if term.Kind != "yes" || term.Via == nil || *term.Via != "claude stop" || term.Reliability == nil || *term.Reliability != "observed" || term.Precision == nil || *term.Precision != "verified" || term.Modes == nil {
		t.Fatalf("unexpected terminate entry: %#v", term)
	}
	ctxEntry := out["odea/session.context.read"]
	if ctxEntry.Kind != "yes" || ctxEntry.Level != "session" {
		t.Fatalf("unexpected context entry: %#v", ctxEntry)
	}
	if out["odea/host.sessions.list"].Kind != "unavailable" {
		t.Errorf("sessions.list kind = %v, want unavailable", out["odea/host.sessions.list"])
	}
	if out["odea/session.permission.answer"].Kind != "not_applicable" {
		t.Errorf("permission.answer kind = %v, want not_applicable", out["odea/session.permission.answer"])
	}
	if out["odea/session.compact.trigger"].Kind != "unsupported" {
		t.Errorf("compact.trigger kind = %v, want unsupported", out["odea/session.compact.trigger"])
	}
}

func TestBuildMachineRepositories_DetectedProposalUnderTrustedRootAndBeyondDepth(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	reqName := "Deep Custom Name"
	snap := machinesapp.MachinesOverviewSnapshot{
		Machines: []machinesports.OverviewMachineRow{
			{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner"},
		},
		Choices: []machinesports.MachineInventoryChoiceRow{
			{MachineID: 1, Kind: "trusted_root", Key: "/srv/trusted", State: "confirmed"},
			{
				MachineID:     1,
				Kind:          "repository",
				Key:           "/srv/trusted/deep-proposal",
				State:         "detected",
				RequestedAt:   &now,
				RequestedName: &reqName,
			},
		},
	}
	insts := []machinesports.OverviewInstallationRow{
		{
			ID:   11,
			Tool: "claude-code",
			Capabilities: []byte(`{"repositories":[
				{"name":"auto-covered","path":"/srv/trusted/auto-covered"}
			]}`),
		},
	}

	idx := buildOverviewMachineIndexes(snap)
	instRes := buildMachineInstallationsAndRepos(1, insts, idx)
	h := &Handler{}
	var machIdx *domain.ProjectIndex
	reposOut, reposToCheck, missingRepos := h.buildMachineRepositories(
		context.Background(),
		7,
		1,
		domain.SpaceKeyAll,
		instRes.reposByKey,
		idx,
		&machIdx,
	)

	if missingRepos != 0 {
		t.Fatalf("missingRepos = %d, want 0", missingRepos)
	}
	if reposToCheck != 1 {
		t.Fatalf("reposToCheck = %d, want 1 (undeclared detected proposal)", reposToCheck)
	}
	if len(reposOut) != 2 {
		t.Fatalf("len(reposOut) = %d, want 2", len(reposOut))
	}

	byKey := make(map[string]machineRepositoryJSON, len(reposOut))
	for _, r := range reposOut {
		byKey[r.Key] = r
	}
	if auto := byKey["/srv/trusted/auto-covered"]; !auto.Checked || !auto.Declared {
		t.Fatalf("auto-covered under trusted_root should stay checked=true declared=true: %+v", auto)
	}
	prop := byKey["/srv/trusted/deep-proposal"]
	if prop.State != "detected" || prop.Checked || prop.Declared || prop.Name != reqName {
		t.Fatalf("unexpected proposed repository view: %+v", prop)
	}
}

func TestBuildMachineGlobalMCPs_UnionAndAbsentTools(t *testing.T) {
	t.Parallel()

	machDecl := map[string]json.RawMessage{
		"local_allowed_global_mcps": json.RawMessage(`["file-only","alpha"]`),
	}
	snap := machinesapp.MachinesOverviewSnapshot{
		Machines: []machinesports.OverviewMachineRow{{ID: 1, Name: "devbox", Kind: "machine"}},
		Choices: []machinesports.MachineInventoryChoiceRow{
			{MachineID: 1, Kind: "global_mcp", Key: "alpha", State: "excluded"},
			{MachineID: 1, Kind: "global_mcp", Key: "beta", State: "confirmed"},
		},
	}
	insts := []machinesports.OverviewInstallationRow{
		{
			ID:           1,
			Tool:         "gemini",
			Capabilities: []byte(`{"mcp":{"project_mode":"injected","global_scope":"auditable","detected_global_mcps":["alpha","beta"]}}`),
		},
		{
			ID:           2,
			Tool:         "cursor-agent",
			Capabilities: []byte(`{"state":"absent","mcp":{"project_mode":"translated","global_scope":"auditable","detected_global_mcps":["ghost"]}}`),
		},
	}
	idx := buildOverviewMachineIndexes(snap)
	instRes := buildMachineInstallationsAndRepos(1, insts, idx)
	items, policy := buildMachineGlobalMCPs(machDecl, instRes.instsOut, idx.choicesByMachine[1]["global_mcp"])
	if !policy.ServerAudit || !policy.FileAudit {
		t.Fatalf("policy = %+v, want both true", policy)
	}
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3 (ghost on absent tool omitted): %+v", len(items), items)
	}
	if items[0].Name != "alpha" || !items[0].AllowedByFile || !items[0].EffectiveAllowed || items[0].State != "excluded" {
		t.Fatalf("alpha union check failed: %+v", items[0])
	}
	if items[1].Name != "beta" || items[1].AllowedByFile || !items[1].EffectiveAllowed || items[1].State != "confirmed" {
		t.Fatalf("beta check failed: %+v", items[1])
	}
	if items[2].Name != "file-only" || !items[2].Missing || !items[2].EffectiveAllowed {
		t.Fatalf("file-only check failed: %+v", items[2])
	}
}
