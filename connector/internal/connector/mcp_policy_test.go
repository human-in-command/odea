package connector

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

func TestAllowedGlobalMCPsConfigRoundTripAndWiring(t *testing.T) {
	roundTrip := func(content string) (*config.MachineConfig, []string) {
		t.Helper()
		conf, err := config.DecodeConfig([]byte(content))
		if err != nil {
			t.Fatal(err)
		}
		conf.Machine = "rewritten"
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

	if _, got := roundTrip(`{"url": "https://odea.example"}`); got != nil {
		t.Fatalf("absent allowed_global_mcps must be nil, got %#v", got)
	}

	if _, got := roundTrip(`{"allowed_global_mcps": []}`); got == nil || len(got) != 0 {
		t.Fatalf("present empty allowed_global_mcps must be non-nil empty, got %#v", got)
	}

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

type recordingGlobalMCPTool struct {
	contract.Tool
	name  string
	calls int
	got   []string
}

func (r *recordingGlobalMCPTool) Name() string { return r.name }

func (r *recordingGlobalMCPTool) WireAllowedGlobalMCPs(allowed []string) {
	r.calls++
	r.got = mcpconf.CloneAllowedGlobals(allowed)
}

func TestServerAllowedGlobalMCPs(t *testing.T) {
	if got := ServerAllowedGlobalMCPs(Choices{}); got != nil {
		t.Fatalf("no decision must leave the audit to config.json, got %#v", got)
	}
	if got := ServerAllowedGlobalMCPs(Choices{GlobalMCPsKind: {}}); got != nil {
		t.Fatalf("empty decisions must stay nil, got %#v", got)
	}
	onlyExcluded := ServerAllowedGlobalMCPs(Choices{GlobalMCPsKind: {"rogue": "excluded"}})
	if onlyExcluded == nil || len(onlyExcluded) != 0 {
		t.Fatalf("excluding alone turns the audit on and allows none, got %#v", onlyExcluded)
	}
	mixed := ServerAllowedGlobalMCPs(Choices{GlobalMCPsKind: {"zeta": "confirmed", "alpha": "confirmed", "rogue": "excluded"}})
	if !slices.Equal(mixed, []string{"alpha", "zeta"}) {
		t.Fatalf("allowed names = %v, want [alpha zeta]", mixed)
	}
}

func TestConfigResponseGlobalMCPsReachChoices(t *testing.T) {
	typed := apiv3.ConnectorConfigResponse{GlobalMCPs: map[string]apiv3.ChoiceState{
		"host-notify": apiv3.ChoiceStateConfirmed,
		"rogue":       apiv3.ChoiceStateExcluded,
		"pending":     apiv3.ChoiceState("detected"),
	}}
	got := ReadChoices(typed)[GlobalMCPsKind]
	if len(got) != 2 || got["host-notify"] != "confirmed" || got["rogue"] != "excluded" {
		t.Fatalf("typed choices = %v", got)
	}
	choices, _, _, _ := decodeConnectorConfig([]byte(`{"machine":"m","version":7,"global_mcps":{"host-notify":"confirmed","rogue":"excluded","x":"detected"}}`))
	raw := choices[GlobalMCPsKind]
	if len(raw) != 2 || raw["host-notify"] != "confirmed" || raw["rogue"] != "excluded" {
		t.Fatalf("raw choices = %v", raw)
	}
	if got := ReadChoices(apiv3.ConnectorConfigResponse{})[GlobalMCPsKind]; len(got) != 0 {
		t.Fatalf("absent global_mcps = %v, want none", got)
	}
}

func TestApplyConfigRewiresGlobalMCPsWithoutRestart(t *testing.T) {
	conf, err := config.DecodeConfig([]byte(`{"allowed_global_mcps": ["from-file"]}`))
	if err != nil {
		t.Fatal(err)
	}
	c := New(conf, "", machine.LocalePath(), func(string) {})
	tool := &recordingGlobalMCPTool{name: "recording"}
	c.Tools = []contract.Tool{tool}

	c.ApplyConfig(apiv3.ConnectorConfigResponse{GlobalMCPs: map[string]apiv3.ChoiceState{
		"host-notify": apiv3.ChoiceStateConfirmed, "rogue": apiv3.ChoiceStateExcluded,
	}})
	if !slices.Equal(tool.got, []string{"from-file", "host-notify"}) {
		t.Fatalf("wired after decisions = %#v, want the union of the file and server names", tool.got)
	}

	c.ApplyConfig(apiv3.ConnectorConfigResponse{})
	if !slices.Equal(tool.got, []string{"from-file"}) || tool.calls != 2 {
		t.Fatalf("wired after removal = %#v after %d calls, want [from-file] after 2", tool.got, tool.calls)
	}

	if got := mcpconf.ReadAllowedGlobals(conf.GlobalMCPs()); !slices.Equal(got, []string{"from-file"}) {
		t.Fatalf("config.json list changed to %v", got)
	}
}

func TestMergedAllowlistIsUnionOfServerAndFile(t *testing.T) {
	server := ServerAllowedGlobalMCPs(Choices{GlobalMCPsKind: {"b": "confirmed", "x": "excluded"}})
	file := mcpconf.ReadAllowedGlobals(&[]string{"a", "b"})
	if got := mcpconf.MergeAllowedGlobals(server, file); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("union = %v, want [a b] (an excluded name the file allows stays allowed)", got)
	}
	if got := mcpconf.MergeAllowedGlobals(ServerAllowedGlobalMCPs(Choices{GlobalMCPsKind: {"x": "excluded"}}), nil); got == nil || len(got) != 0 {
		t.Fatalf("exclusion only = %#v, want non-nil empty", got)
	}
	if got := mcpconf.MergeAllowedGlobals(nil, nil); got != nil {
		t.Fatalf("no audit = %#v, want nil", got)
	}
}

func TestDeclarationCarriesLocalAllowedGlobalMCPs(t *testing.T) {
	declared := func(content string) (*[]string, string) {
		t.Helper()
		conf, err := config.DecodeConfig([]byte(content))
		if err != nil {
			t.Fatal(err)
		}
		c := &Connector{Conf: conf}
		list := c.localAllowedGlobalMCPs()
		raw, err := json.Marshal(DeclarationBodyPayload{System: machine.SystemView(contract.System{}), LocalAllowedGlobalMCPs: list})
		if err != nil {
			t.Fatal(err)
		}
		return list, string(raw)
	}
	got, raw := declared(`{"url": "https://odea.example"}`)
	if got != nil || strings.Contains(raw, "local_allowed_global_mcps") {
		t.Fatalf("absent key must not be declared, got %v in %s", got, raw)
	}
	got, raw = declared(`{"allowed_global_mcps": []}`)
	if got == nil || len(*got) != 0 || !strings.Contains(raw, `"local_allowed_global_mcps":[]`) {
		t.Fatalf("empty list must be declared as [], got %v in %s", got, raw)
	}
	got, raw = declared(`{"allowed_global_mcps": ["b", "a", "a"]}`)
	if got == nil || !slices.Equal(*got, []string{"a", "b"}) || !strings.Contains(raw, `"local_allowed_global_mcps":["a","b"]`) {
		t.Fatalf("declared list = %v in %s, want [a b]", got, raw)
	}
}

func TestDeclarationLeavesOutNamesOdeaRefuses(t *testing.T) {
	long := strings.Repeat("n", mcpconf.MaxDeclaredGlobalName+1)
	atLimit := strings.Repeat("n", mcpconf.MaxDeclaredGlobalName)
	conf := &config.MachineConfig{AllowedGlobalMCPs: &[]string{
		"good", "https://example.test/mcp", "bad\nname", "bad\x7fname", long, atLimit, "  ", "",
	}}
	c := &Connector{Conf: conf}
	got := c.localAllowedGlobalMCPs()
	if got == nil || !slices.Equal(*got, []string{"good", atLimit}) {
		t.Fatalf("declared = %v, want only the names Odea accepts", got)
	}
	local := mcpconf.ReadAllowedGlobals(conf.GlobalMCPs())
	for _, kept := range []string{"https://example.test/mcp", long} {
		if !slices.Contains(local, kept) {
			t.Fatalf("local allowlist lost %q", kept)
		}
	}
	only := &Connector{Conf: &config.MachineConfig{AllowedGlobalMCPs: &[]string{"http://x"}}}
	if got := only.localAllowedGlobalMCPs(); got == nil || len(*got) != 0 {
		t.Fatalf("declared = %v, want empty non-nil", got)
	}
}

func TestMachineAllowedGlobalMCPsKeepsTheFileList(t *testing.T) {
	fileOnly := &config.MachineConfig{AllowedGlobalMCPs: &[]string{"x"}}
	absent := &config.MachineConfig{}
	newWired := func(conf *config.MachineConfig) (*Connector, *recordingGlobalMCPTool) {
		c := New(conf, "", machine.LocalePath(), func(string) {})
		tool := &recordingGlobalMCPTool{name: "recording"}
		c.Tools = []contract.Tool{tool}
		c.wireGlobalMCPs(c.choices)
		return c, tool
	}

	c, tool := newWired(fileOnly)
	if !slices.Equal(tool.got, []string{"x"}) {
		t.Fatalf("file only, before any read = %#v, want [x]", tool.got)
	}
	c.ApplyConfig(apiv3.ConnectorConfigResponse{})
	if !slices.Equal(tool.got, []string{"x"}) {
		t.Fatalf("file only, after a read = %#v, want [x]", tool.got)
	}

	if got := MachineAllowedGlobalMCPs(fileOnly, Choices{}); !slices.Equal(got, []string{"x"}) {
		t.Fatalf("MachineAllowedGlobalMCPs(file only) = %#v", got)
	}

	c, tool = newWired(absent)
	c.ApplyConfig(apiv3.ConnectorConfigResponse{})
	if tool.got != nil {
		t.Fatalf("no file, no decision = %#v, want nil", tool.got)
	}

	c, tool = newWired(fileOnly)
	c.ApplyConfig(apiv3.ConnectorConfigResponse{GlobalMCPs: map[string]apiv3.ChoiceState{"y": apiv3.ChoiceStateConfirmed}})
	if !slices.Equal(tool.got, []string{"x", "y"}) {
		t.Fatalf("file and server = %#v, want [x y]", tool.got)
	}
}

func TestDeclarationDeclaresTrimmedNames(t *testing.T) {
	// The declaration carries the trimmed name the server stores: whitespace around a name changes
	// nothing.
	conf := &config.MachineConfig{AllowedGlobalMCPs: &[]string{"\tfoo", "foo\n", "  ", " bar "}}
	c := &Connector{Conf: conf}
	got := c.localAllowedGlobalMCPs()
	if got == nil || !slices.Equal(*got, []string{"bar", "foo"}) {
		t.Fatalf("declared = %v, want [bar foo]", got)
	}
}
