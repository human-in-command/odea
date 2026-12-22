package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func writeCodexConfig(t *testing.T, c *Codex, body string) {
	t.Helper()
	if err := os.MkdirAll(c.home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.home, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalMCPAuditReadsTheDaemonsConfig(t *testing.T) {
	c := trialCodex(t, nil)
	writeCodexConfig(t, c, "[mcp_servers.rogue]\ncommand='x'\nenv={TOKEN='FAKE-SECRET'}\n[mcp_servers.off]\nenabled=false\n")
	if err := c.checkGlobalMCP(); err != nil {
		t.Fatalf("no list: audit off, got %v", err)
	}
	c.WireAllowedGlobalMCPs([]string{})
	err := c.checkGlobalMCP()
	if err == nil || !strings.Contains(err.Error(), `"rogue"`) || strings.Contains(err.Error(), "FAKE-SECRET") {
		t.Fatalf("want a refusal naming rogue only, got %v", err)
	}
	c.WireAllowedGlobalMCPs([]string{"rogue"})
	if err := c.checkGlobalMCP(); err != nil {
		t.Fatalf("allowed server refused: %v", err)
	}
}

func TestRefusedGlobalMCPKeepsTheMessageForLater(t *testing.T) {
	c := trialCodex(t, nil)
	writeCodexConfig(t, c, "[mcp_servers.rogue]\ncommand='x'\n")
	c.WireAllowedGlobalMCPs([]string{})
	l := &codexDelivery{tool: c, key: trialThread, mailbox: mailboxOf(c.mailboxes, trialThread), handed: map[string]bool{}}
	msg := &contract.DeliveryMessage{ID: "7"}
	if err := l.Deliver("hello", msg); err == nil || !strings.Contains(err.Error(), "rogue") {
		t.Fatalf("want a refusal naming rogue, got %v", err)
	}
	if len(l.handed) != 0 || pending(l.mailbox) {
		t.Fatal("a refused message is neither marked handed nor put in the box")
	}
}

func TestHeldMailboxSaysWhyOnce(t *testing.T) {
	c := trialCodex(t, nil)
	writeCodexConfig(t, c, "[mcp_servers.rogue]\ncommand='x'\n")
	var said []contract.TurnResult
	c.OnTurn(func(r contract.TurnResult) { said = append(said, r) })
	c.WireAllowedGlobalMCPs([]string{})
	l := &codexDelivery{tool: c, key: trialThread}
	if !l.heldByAudit() || !l.heldByAudit() {
		t.Fatal("the box must be held")
	}
	if len(said) != 1 || !strings.Contains(said[0].Cause, "rogue") || said[0].GaveUp {
		t.Fatalf("want the reason said once, got %+v", said)
	}
	c.WireAllowedGlobalMCPs([]string{"rogue"})
	if l.heldByAudit() || len(said) != 2 || said[1].Cause != "" {
		t.Fatalf("the lifted hold clears the failure, got %+v", said)
	}
}
