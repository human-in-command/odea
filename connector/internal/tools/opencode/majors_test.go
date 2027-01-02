package opencode

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/tools/turnspine"
)

func writeFakeBinary(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("stub"), 0o600); err != nil {
		t.Fatalf("write fake bin %s: %v", name, err)
	}
	return p
}

func TestOpenCodeDetectMajorsAndSideBySideDBIsolation(t *testing.T) {
	dir := t.TempDir()
	bin1 := writeFakeBinary(t, dir, "opencode")
	bin2 := writeFakeBinary(t, dir, "opencode2")

	versions := map[string]string{
		bin1: "1.19.6",
		bin2: "2.7.0",
	}

	t.Run("single major leaves OPENCODE_DB untouched", func(t *testing.T) {
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return []string{bin2} },
			probeVersion:    func(b string) string { return versions[b] },
		}
		agent.FileState = filepath.Join(dir, "state", "opencode.json")
		majors, err := agent.DetectMajors()
		if err != nil || len(majors) != 1 || majors[0].Major != "2" {
			t.Fatalf("single major detect: %v %+v", err, majors)
		}
		if sup := agent.sideBySideDBSup("2", false, nil); len(sup) != 0 {
			t.Fatalf("expected no OPENCODE_DB when only one major installed, got %+v", sup)
		}
	})

	t.Run("two coexisting majors isolate major 2 OPENCODE_DB only", func(t *testing.T) {
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return []string{bin2, bin1, bin1} },
			probeVersion:    func(b string) string { return versions[b] },
		}
		agent.FileState = filepath.Join(dir, "state", "opencode.json")
		majors, err := agent.DetectMajors()
		if err != nil || len(majors) != 2 {
			t.Fatalf("coexisting majors detect: %v %+v", err, majors)
		}
		if majors[0].Major != "1" || majors[1].Major != "2" {
			t.Fatalf("expected sorted majors [1, 2], got %+v", majors)
		}
		if sup := agent.sideBySideDBSup("1", false, nil); len(sup) != 0 {
			t.Fatalf("major 1 must not override OPENCODE_DB, got %+v", sup)
		}
		sup2 := agent.sideBySideDBSup("2", false, nil)
		wantDB := filepath.Join(dir, "state", "opencode-v2.db")
		if len(sup2) != 1 || sup2[0][0] != "OPENCODE_DB" || sup2[0][1] != wantDB {
			t.Fatalf("major 2 OPENCODE_DB = %+v, want %q", sup2, wantDB)
		}
		if supOverride := agent.sideBySideDBSup("2", false, map[string]string{"OPENCODE_DB": "/custom/db"}); len(supOverride) != 0 {
			t.Fatalf("explicit OPENCODE_DB must not be overridden, got %+v", supOverride)
		}
	})

	t.Run("rejects path traversal and non-numeric majors for OPENCODE_DB", func(t *testing.T) {
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return []string{bin1, bin2} },
			probeVersion:    func(b string) string { return versions[b] },
		}
		agent.FileState = filepath.Join(dir, "state", "opencode.json")
		for _, bad := range []string{"", "../evil", "2/../../evil", `2\evil`, "v2", "2.0"} {
			if sup := agent.sideBySideDBSup(bad, true, nil); len(sup) != 0 {
				t.Fatalf("non-numeric major %q must not build OPENCODE_DB, got %+v", bad, sup)
			}
		}
	})

	t.Run("persisted isolated DB stays pinned on resume after major 1 is uninstalled", func(t *testing.T) {
		installed := []string{bin1, bin2}
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return installed },
			probeVersion:    func(b string) string { return versions[b] },
		}
		agent.FileState = filepath.Join(dir, "state", "opencode.json")
		conv := &conversation{Record: turnspine.NewRecord("job-1", "job-1", dir, "odea", "", "m")}
		wantDB := filepath.Join(dir, "state", "opencode-v2.db")
		launchSup := agent.pinLaunchMajorAndDBSup(conv, bin2, "2", nil)
		if len(launchSup) != 1 || launchSup[0][1] != wantDB || !conv.IsolatedDB {
			t.Fatalf("launch pin failed: sup=%+v isolated=%v", launchSup, conv.IsolatedDB)
		}
		installed = []string{bin2}
		resumeSup := agent.sideBySideDBSup(conv.SpineToolVersionMajor(), conv.IsolatedDB, nil)
		if len(resumeSup) != 1 || resumeSup[0][0] != "OPENCODE_DB" || resumeSup[0][1] != wantDB {
			t.Fatalf("resume after major 1 removal lost isolated DB: got %+v, want %q", resumeSup, wantDB)
		}
	})

	t.Run("same-major conversation never falls back to another major on turn resume", func(t *testing.T) {
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return []string{bin2} },
			probeVersion:    func(b string) string { return versions[b] },
		}
		agent.wire()
		if got := agent.resolveMajorBinary("2"); got != bin2 {
			t.Fatalf("resolveMajorBinary(2) = %q, want %q", got, bin2)
		}
		if got := agent.resolveMajorBinary("1"); got != "" {
			t.Fatalf("missing major 1 must return empty binary, got %q", got)
		}
	})

	t.Run("launch major feeds v1/v2 driver selector and per-binary VersionCache re-reads only on binary change", func(t *testing.T) {
		probeCalls := map[string]int{}
		verByBin := map[string]string{bin1: "1.19.6", bin2: "2.7.0"}
		agent := &Agent{
			Core:            turnspine.NewCore[*conversation](Tool, nil, &config.ToolConfig{}, func(string) {}),
			majorCandidates: func() []string { return []string{bin1, bin2} },
			probeVersion: func(binary string) string {
				probeCalls[binary]++
				return verByBin[binary]
			},
		}
		if drv := agent.driverForLaunch(bin1, "1"); drv.Major() != "1" {
			t.Fatalf("driverForLaunch(1) = %q, want 1", drv.Major())
		}
		if drv := agent.driverForLaunch(bin2, "2"); drv.Major() != "2" {
			t.Fatalf("driverForLaunch(2) = %q, want 2", drv.Major())
		}
		if _, err := agent.DetectMajors(); err != nil {
			t.Fatalf("first DetectMajors: %v", err)
		}
		if _, err := agent.DetectMajors(); err != nil {
			t.Fatalf("second DetectMajors: %v", err)
		}
		if probeCalls[bin1] != 1 || probeCalls[bin2] != 1 {
			t.Fatalf("unchanged binaries should hit VersionCache: calls=%v", probeCalls)
		}
		verByBin[bin2] = "2.8.1"
		if err := os.WriteFile(bin2, []byte("updated-binary-content"), 0o600); err != nil {
			t.Fatalf("rewrite bin2: %v", err)
		}
		majors, err := agent.DetectMajors()
		if err != nil || len(majors) != 2 || majors[1].Version != "2.8.1" {
			t.Fatalf("changed bin2 not refreshed: %v %+v", err, majors)
		}
		if probeCalls[bin1] != 1 || probeCalls[bin2] != 2 {
			t.Fatalf("only changed bin2 should be re-probed: calls=%v", probeCalls)
		}
	})
}
