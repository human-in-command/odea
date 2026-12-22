package dsh

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/tools/turnspine"
)

const patchYML = `
- insert:
    - id: mcp-a
      name: '@deepseek-ai/dsh-mcp-client'
      config: {serverName: row, env: {TOKEN: FAKE-SECRET}}
    - id: mcp-b
      name: '@deepseek-ai/dsh-mcp-client'
      disabled: true
      config: {serverName: off}
- id: mcp
  config:
    servers:
      managed: &m {command: npx}
      alias: *m
      stopped: {enabled: false}
      expression: {enabled: !!js 'false'}
`

func TestPatchServersReadsRowsAndTheManagersTable(t *testing.T) {
	t.Parallel()
	got, err := patchServers([]byte(patchYML))
	slices.Sort(got)
	if want := []string{"alias", "expression", "managed", "row"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
	for _, unreadable := range []string{
		"- config: {serverName: !!js 'x'}",
		"- config: {servers: !!js 'x'}",
		"- <<: {config: {serverName: hidden}}",
		"- [unclosed",
	} {
		if _, err := patchServers([]byte(unreadable)); err == nil {
			t.Errorf("%q must be unreadable", unreadable)
		}
	}
}

func TestRefusedGlobalMCPKeepsTheDshSessionWaiting(t *testing.T) {
	t.Parallel()
	a, _ := newTestAgent(t)
	path := filepath.Join(a.homeDir, "cordis.patch.yml")
	if err := os.MkdirAll(a.homeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(patchYML), 0o600); err != nil {
		t.Fatal(err)
	}
	a.WireAllowedGlobalMCPs([]string{"alias", "expression", "managed"})
	err := a.checkGlobalMCP()
	if err == nil || !strings.Contains(err.Error(), `"row"`) || strings.Contains(err.Error(), "FAKE-SECRET") {
		t.Fatalf("want a refusal naming row only, got %v", err)
	}
	repo := filepath.Join(a.Home, "repo")
	a.Retain(&conversation{
		Record:    turnspine.Record{Key: "dsh-1-1", Job: "dsh-1-1", Folder: repo},
		SessionID: "session-0123456789",
	})
	_, outcome, ok := a.prepareTurn("dsh-1-1", []turnspine.Entry{{ID: "m1", Text: "hi"}})
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
}
