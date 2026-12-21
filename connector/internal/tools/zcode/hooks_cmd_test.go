package zcode

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/hooks"
)

// on Windows ZCode passes the command to cmd.exe — double quotes; elsewhere, the
// previous POSIX shell quoting.
func TestZCodeHooksWindowsQuoting(t *testing.T) {
	const w = `C:\Users\emma\.odea\bin\odea.exe`
	for _, h := range zcodeHooksFor(w, "windows") {
		if !strings.HasPrefix(h.Command, `"`+w+`" shim zcode `) || strings.Contains(h.Command, "'") {
			t.Fatalf("windows : %s", h.Command)
		}
		if !hooks.IsOurs(h.Command) {
			t.Fatalf("non reconnue : %s", h.Command)
		}
	}
	for _, h := range zcodeHooksFor("/home/alice/.odea bin/odea", "linux") {
		if !strings.HasPrefix(h.Command, `'/home/alice/.odea bin/odea' shim zcode `) {
			t.Fatalf("linux : %s", h.Command)
		}
	}
}

// A hook installed with apostrophes (the former form) is replaced in place by the
// cmd quoting, without duplicate or foreign hook touched.
func TestZCodeHooksApostrophesReplaced(t *testing.T) {
	const w = `C:\Users\emma\.odea\bin\odea.exe`
	dir, path := setupZCodeConfig(t, `{"hooks":{"enabled":true,"events":{
	  "SessionStart":[{"hooks":[{"type":"command","command":"'C:\\Users\\emma\\.odea\\bin\\odea.exe' cale zcode demarrer","enabled":true,"timeout":15}]}],
	  "Stop":[{"hooks":[{"type":"command","command":"autre-hook","enabled":true}]}]}}}`)
	if _, err := ZCodeFile(dir).InstallHooks(zcodeHooksFor(w, "windows"), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	cfg, _ := readZCodeConfig(t, path)
	ss := cfg.Hooks.Events["SessionStart"]
	if len(ss) != 1 {
		t.Fatalf("SessionStart : %d groupes", len(ss))
	}
	g, _ := json.Marshal(ss)
	if strings.Contains(string(g), `'C:`) || !strings.Contains(string(g), `\"C:\\Users\\emma\\.odea\\bin\\odea.exe\" shim zcode start`) {
		t.Fatalf("SessionStart : %s", string(g))
	}
	stopJSON, _ := json.Marshal(cfg.Hooks.Events["Stop"])
	if !strings.Contains(string(stopJSON), "autre-hook") || !strings.Contains(string(stopJSON), "shim zcode stop") {
		t.Fatalf("Stop : %s", string(stopJSON))
	}
}

// Repairing a config that accumulated legacy `cale` hooks next to `shim` hooks
// leaves exactly one Odea hook per event, whatever the binary path used.
func TestZCodeRepairRemovesLegacyAndDuplicates(t *testing.T) {
	for _, old := range []string{"/home/alice/.odea/bin/odea", "/usr/local/bin/odea"} {
		dir, path := setupZCodeConfig(t, `{"hooks":{"enabled":true,"events":{
		  "SessionStart":[{"hooks":[{"type":"command","command":"`+old+` cale zcode demarrer","enabled":true}]},
		                  {"hooks":[{"type":"command","command":"`+old+` shim zcode start","enabled":true}]}],
		  "UserPromptSubmit":[{"hooks":[{"type":"command","command":"`+old+` cale zcode prompt","enabled":true},
		                                {"type":"command","command":"`+old+` shim zcode prompt","enabled":true}]}],
		  "Stop":[{"hooks":[{"type":"command","command":"`+old+` cale zcode fin","enabled":true}]},
		          {"hooks":[{"type":"command","command":"autre-hook","enabled":true}]},
		          {"hooks":[{"type":"command","command":"`+old+` shim zcode stop","enabled":true}]}]}}}`)
		backups := t.TempDir()
		for i := 0; i < 2; i++ { // repairing twice stays stable
			if _, err := ZCodeFile(dir).InstallHooks(ZCodeHooks("/home/alice/.odea/bin/odea"), backups); err != nil {
				t.Fatal(err)
			}
		}
		cfg, _ := readZCodeConfig(t, path)
		allBytes, _ := json.Marshal(cfg.Hooks.Events)
		all := string(allBytes)
		if strings.Contains(all, "cale zcode") {
			t.Fatalf("%s: legacy hook left: %s", old, all)
		}
		for _, e := range []string{"SessionStart", "UserPromptSubmit", "Stop"} {
			evBytes, _ := json.Marshal(cfg.Hooks.Events[e])
			if n := strings.Count(string(evBytes), "shim zcode"); n != 1 {
				t.Fatalf("%s %s: %d agora hooks: %s", old, e, n, all)
			}
		}
		stopBytes, _ := json.Marshal(cfg.Hooks.Events["Stop"])
		if !strings.Contains(string(stopBytes), "autre-hook") {
			t.Fatalf("foreign hook lost: %s", all)
		}
	}
}
