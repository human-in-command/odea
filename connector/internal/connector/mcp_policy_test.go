package connector

import (
	"slices"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
)

func TestAllowedGlobalMCPsConfigRoundTripAndWiring(t *testing.T) {
	roundTrip := func(content string) (*config.MachineConfig, []string) {
		t.Helper()
		conf, err := config.DecodeConfig([]byte(content))
		if err != nil {
			t.Fatal(err)
		}
		conf.Machine = "rewritten" // a change forces a canonical rewrite
		written, err := config.EncodeConfig(conf)
		if err != nil {
			t.Fatal(err)
		}
		again, err := config.DecodeConfig(written)
		if err != nil {
			t.Fatal(err)
		}
		return again, mcpconf.ReadAllowedGlobals(again.GlobalMCPs())
	}

	// Absent key stays nil (opt-in disabled).
	if _, got := roundTrip(`{"url": "https://odea.example"}`); got != nil {
		t.Fatalf("absent allowed_global_mcps must be nil, got %#v", got)
	}

	// Present empty list stays non-nil empty slice (opt-in enabled, allow none).
	if _, got := roundTrip(`{"allowed_global_mcps": []}`); got == nil || len(got) != 0 {
		t.Fatalf("present empty allowed_global_mcps must be non-nil empty, got %#v", got)
	}

	// Present non-empty list survives a rewrite and wires into tools.
	internal, got := roundTrip(`{"allowed_global_mcps": ["host-notify"]}`)
	if !slices.Equal(got, []string{"host-notify"}) {
		t.Fatalf("rewrite dropped allowed_global_mcps: %v", got)
	}

	c := New(internal, "", machine.LocalePath(), func(string) {})
	wired := 0
	for _, tool := range c.Tools {
		if _, ok := tool.(contract.GlobalMCPPolicy); ok {
			wired++
		}
	}
	if wired < 3 {
		t.Fatalf("expected at least 3 tools implementing GlobalMCPPolicy (gemini, cursor-agent, zcode), got %d", wired)
	}
}
