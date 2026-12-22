package connector

import (
	"odea/connector/internal/testhome"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/connector/internal/providers"
	"odea/connector/internal/tools/claude"
)

func TestClaudeStoredLoginQuotaSetting(t *testing.T) {
	if !ClaudeStoredLoginQuota(nil) {
		t.Fatal("nil config must keep stored-login quota enabled by default")
	}
	if !ClaudeStoredLoginQuota(&config.MachineConfig{}) {
		t.Fatal("omitted setting must keep stored-login quota enabled by default")
	}
	if !ClaudeStoredLoginQuota(quotaSetting(true)) {
		t.Fatal("explicit true must keep stored-login quota enabled")
	}
	if ClaudeStoredLoginQuota(quotaSetting(false)) {
		t.Fatal("explicit false must disable stored-login quota")
	}
}

func TestNewWiresClaudeStoredLoginQuota(t *testing.T) {
	testhome.Set(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	cDefault := New(&config.MachineConfig{}, "", machine.LocalePath(), nil)
	var anDefault *providers.Anthropic
	for _, p := range cDefault.Providers {
		if a, ok := p.(*providers.Anthropic); ok {
			anDefault = a
		}
	}
	if anDefault == nil || anDefault.DisableStoredLoginQuota {
		t.Fatalf("default connector must keep DisableStoredLoginQuota=false: %+v", anDefault)
	}

	cOff := New(quotaSetting(false), "", machine.LocalePath(), nil)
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

func quotaSetting(enabled bool) *config.MachineConfig {
	return &config.MachineConfig{ClaudeStoredLoginQuota: &enabled}
}
