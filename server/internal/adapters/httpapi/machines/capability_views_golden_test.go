package machines

import (
	"context"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/server/internal/testgolden"
)

// What the machines screen reads of stored capability documents, well formed or
// not, must not move when the server changes how it reads them.

var goldenNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

const goldenMachineCaps = `{
  "present": {
    "odea/host.fs.browse": {"via": " walk ", "reliability": "observe", "precision": "verified", "modes": ["a", "b"]},
    "odea/session.terminate": "yes",
    "odea/host.models.list": {"via": 3, "modes": null}
  },
  "missing": {
    "odea/host.fs.browse": "shadowed by present",
    "odea/account.quota.read": "no meter",
    "odea/host.sessions.list": null,
    "odea/session.compact.trigger": 7,
    "odea/session.permission.answer": ""
  },
  "missing_kinds": {"odea/host.sessions.list": "unsupported", "odea/session.compact.trigger": 4},
  "missing_codes": {"odea/account.quota.read": "unmeasured"},
  "contract": null,
  "scopes": {"state": "ok", "items": [{"name": "odea-x", "kind": "leftover", "processes": 2, "main_process": "sh", "memory_bytes": 5, "extra": 1}], "extra": 1},
  "declared_at": "2026-12-20T11:00:00Z",
  "connector": {"version": " 1.2.3 ", "fingerprint": 5, "Version": "other case"},
  "local_allowed_global_mcps": ["file-only", "alpha"],
  "inventory": {
    "tools": [
      {"tool": " claude-code ", "installed": true, "version": "2.0", "source_version": 3},
      {"tool": "codex", "installed": "yes", "version": null},
      {"tool": "gemini"},
      "not an object",
      null
    ],
    "roots": [{"path": "/srv/a"}, {"path": "/srv/b", "state": "confirmed"}, 4],
    "tool_accounts": [
      {"provider": " anthropic ", "label": "Max", "state": "confirme", "stable_identifier": "id-1"},
      {"provider": "openai", "label": 3, "stable_identifier": true}
    ],
    "accounts": [{"provider": "shadowed"}]
  }
}`

const goldenInstallationCaps = `{
  "state": "confirmed",
  "provider_label": "Label",
  "present": {
    "odea/host.session.spawn": {"via": "cli", "reliability": "declare"},
    "odea/session.terminate": null
  },
  "missing": {"odea/session.effort.set": "not supported", "odea/session.context.read": null},
  "missing_kinds": {"odea/session.effort.set": "not_applicable"},
  "models": [
    {"id": " m1 ", "default": true, "window": 200000},
    {"id": "m2", "default": null, "window": null},
    {"id": "m3", "default": "yes"},
    {"label": "no id"},
    "bare"
  ],
  "repositories_detail": [
    {"name": " app ", "path": " /srv/app ", "extra": 1},
    {"path": "/srv/unnamed"},
    {"name": "no path"},
    "/srv/a-string",
    null
  ],
  "repositories": [{"name": "shadowed", "path": "/srv/shadowed"}],
  "mcp": {"project_mode": "injected", "global_scope": "auditable", "detected_global_mcps": ["alpha", "beta"]}
}`

func goldenSnapshot() machinesapp.MachinesOverviewSnapshot {
	account := int64(5)
	return machinesapp.MachinesOverviewSnapshot{
		Machines: []machinesports.OverviewMachineRow{
			{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner", Capabilities: []byte(goldenMachineCaps)},
			{ID: 2, Name: "bare", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner", Capabilities: []byte(`[1]`)},
			{ID: 3, Name: "empty", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner", Capabilities: []byte(`{"scopes": "none", "inventory": {}, "declared_at": "", "local_allowed_global_mcps": ["a", 1]}`)},
		},
		Choices: []machinesports.MachineInventoryChoiceRow{
			{MachineID: 1, Kind: "tool", Key: "claude-code", State: "detected"},
			{MachineID: 1, Kind: "root", Key: "/srv/b", State: "confirmed"},
			{MachineID: 1, Kind: "trusted_root", Key: "/srv/b", State: "confirmed"},
			{MachineID: 1, Kind: "global_mcp", Key: "alpha", State: "excluded"},
			{MachineID: 1, Kind: "tool_account", Key: "5", State: "excluded"},
		},
		ToolAccounts: []machinesports.OverviewToolAccountRow{
			{ID: 5, Provider: "anthropic", Label: "Max", Type: "subscription", Key: "anthropic:x", CreatedAt: goldenNow, Capabilities: []byte(`{
			  "provider_label": " Claude ", "plan": " max ", "identifier": "hidden", "note": {"z": 1, "a": "<x>"},
			  "backoff": {"n": 1}, "read_backoff": {"n": 1}, "main": "devbox",
			  "present": {"odea/account.quota.read": {"via": "api"}},
			  "machines": {
			    "devbox": {"tools": ["claude-code", "", 3], "state": "detected", "seen_at": "2026-12-20T10:00:00Z", "error": 4},
			    "bare": {"key": "other", "error": "boom", "error_code": "rate_limited"},
			    "broken": "no"
			  }
			}`)},
			{ID: 6, Provider: "openai", Label: "", Type: "api", CreatedAt: goldenNow, Capabilities: []byte(`{"provider_label": 3, "plan": null}`)},
			{ID: 7, Provider: "openai", Label: "none", Type: "api", CreatedAt: goldenNow},
		},
		DetailsByMachine: map[int64]machinesapp.MachineOverviewDetail{
			1: {
				Installations: []machinesports.OverviewInstallationRow{
					{ID: 11, Tool: "claude-code", ToolAccountID: &account, Capabilities: []byte(goldenInstallationCaps)},
					{ID: 12, Tool: "codex", Capabilities: []byte(`{"state": " absent ", "repositories": [{"path": "/srv/hidden"}], "mcp": {"global_scope": "auditable", "detected_global_mcps": ["ghost"]}}`)},
					{ID: 13, Tool: "gemini", Capabilities: []byte(`{"repositories_detail": [], "repositories": [{"path": "/srv/not-read"}], "mcp": 3, "models": "all"}`)},
					{ID: 14, Tool: "opencode", Capabilities: []byte(`{"repositories_detail": null, "repositories": [{"path": "/srv/listed"}], "credential_missing": true}`)},
					{ID: 15, Tool: "cursor-agent", Capabilities: []byte(`"text"`)},
				},
				OpenSessions: []machinesports.OverviewMachineSessionRow{{
					SessionID: 21, Code: "abcde", AgentType: "claude-code", StartedAt: goldenNow, LastSeenAt: goldenNow,
					Capabilities: []byte(`{"tool": "claude-code", "version": "2", "declared_at": "2026-12-20T11:00:00Z", "present": {"odea/session.context.read": {"via": "transcript"}}, "missing": {"odea/session.wake.push": null}}`),
				}},
			},
		},
	}
}

func TestMachinesOverviewCapabilityViewsGolden(t *testing.T) {
	t.Parallel()
	snap := goldenSnapshot()
	idx := buildOverviewMachineIndexes(snap)
	accounts := buildOverviewToolAccounts(goldenNow, snap, idx, nil)

	h := &Handler{}
	actor := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	var machines []machineOverviewJSON
	var machIdx *domain.ProjectIndex
	for _, mr := range snap.Machines {
		detail := snap.DetailsByMachine[mr.ID]
		detail.Machine = mr
		machines = append(machines, h.buildMachineOverviewJSON(context.Background(), actor, domain.SpaceKeyAll, goldenNow, detail, idx, &machIdx, machinesapp.NewUnreadParts(nil)))
	}
	testgolden.Assert(t, "overview_tool_accounts", accounts)
	testgolden.Assert(t, "overview_machines", machines)
}
