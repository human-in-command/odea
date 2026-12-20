package connector

import (
	"testing"

	"odea/connector/internal/machine"
	"odea/connector/internal/providers"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/tools/claude"
)

func TestClaudeStoredLoginQuotaSetting(t *testing.T) {
	if !ClaudeStoredLoginQuota(nil) {
		t.Fatal("nil config must keep stored-login quota enabled by default")
	}
	if !ClaudeStoredLoginQuota(pyjson.O()) {
		t.Fatal("omitted setting must keep stored-login quota enabled by default")
	}
	if !ClaudeStoredLoginQuota(pyjson.O("claude_stored_login_quota", true)) {
		t.Fatal("explicit true must keep stored-login quota enabled")
	}
	if ClaudeStoredLoginQuota(pyjson.O("claude_stored_login_quota", false)) {
		t.Fatal("explicit false must disable stored-login quota")
	}
}

func TestNewWiresClaudeStoredLoginQuota(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	cDefault := New(pyjson.O(), "", machine.LocalePath(), nil)
	var anDefault *providers.Anthropic
	for _, p := range cDefault.Providers {
		if a, ok := p.(*providers.Anthropic); ok {
			anDefault = a
		}
	}
	if anDefault == nil || anDefault.DisableStoredLoginQuota {
		t.Fatalf("default connector must keep DisableStoredLoginQuota=false: %+v", anDefault)
	}

	cOff := New(pyjson.O("claude_stored_login_quota", false), "", machine.LocalePath(), nil)
	var anOff *providers.Anthropic
	for _, p := range cOff.Providers {
		if a, ok := p.(*providers.Anthropic); ok {
			anOff = a
		}
	}
	if anOff == nil || !anOff.DisableStoredLoginQuota || anOff.SessionQuotas == nil {
		t.Fatalf("expected DisableStoredLoginQuota=true and wired SessionQuotas: %+v", anOff)
	}
	for _, tl := range cOff.Tools {
		if cl, ok := tl.(*claude.Claude); ok {
			if got := cl.CatalogModels(); len(got) == 0 {
				t.Fatal("expected static fallback models when stored login is disabled")
			}
		}
	}
}
