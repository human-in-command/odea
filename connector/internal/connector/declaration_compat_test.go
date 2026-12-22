package connector

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/toolcompat"
)

// plainCompatTool implements contract.Tool only: it declares no tested range.
type plainCompatTool struct{ name string }

func (p *plainCompatTool) Name() string      { return p.name }
func (p *plainCompatTool) ShortName() string { return p.name }
func (p *plainCompatTool) Label() string     { return p.name }
func (p *plainCompatTool) DetectInstallation() (*contract.Installation, error) {
	return nil, nil
}
func (p *plainCompatTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (p *plainCompatTool) Version(*contract.LocalSession) string { return "" }

// declaredInstallationJSON builds the installation entry of tool `tool` the way
// the declaration sends it, and returns its JSON object.
func declaredInstallationJSON(t *testing.T, tool contract.Tool, inst *contract.Installation, excluded bool) map[string]any {
	t.Helper()
	name := tool.Name()
	c := &Connector{
		Conf:          &config.MachineConfig{},
		Tools:         []contract.Tool{tool},
		states:        map[string]string{name: "confirmed"},
		installations: map[string]*contract.Installation{},
		repos:         map[string]repos{},
		Journal:       func(string) {},
	}
	if inst != nil {
		c.installations[name] = inst
	}
	entry := c.buildDeclarationInstallation(name, excluded, map[string]string{}, map[string]string{}, nil)
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

// A version inside, above and below the declared range gets the matching
// closed-list status, and the range travels with it.
func TestDeclarationCarriesTestedRangeAndStatus(t *testing.T) {
	r := toolcompat.VersionRange{Min: "1.0.0", Max: "1.9.9"}
	tests := []struct {
		version string
		want    string
	}{
		{"1.5.0", "supported"},
		{"2.0.0", "untested_newer"},
		{"0.9.0", "unsupported_older"},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			tool := &compatFakeTool{name: "fake", r: r}
			obj := declaredInstallationJSON(t, tool, &contract.Installation{Tool: "fake", Version: tc.version}, false)
			if got := obj["compat_status"]; got != tc.want {
				t.Errorf("compat_status = %v, want %q", got, tc.want)
			}
			if got := obj["tested_min_version"]; got != "1.0.0" {
				t.Errorf("tested_min_version = %v, want %q", got, "1.0.0")
			}
			if got := obj["tested_max_version"]; got != "1.9.9" {
				t.Errorf("tested_max_version = %v, want %q", got, "1.9.9")
			}
		})
	}
}

// Calendar versions with zero-padded fields are normalized before the range
// check, so they get the status of their real date.
func TestDeclarationCalendarVersionLeadingZeros(t *testing.T) {
	r := toolcompat.VersionRange{Min: "2026.5.0", Max: "2026.12.31"}
	tests := []struct {
		version string
		want    string
	}{
		{"2026.12.01-2cce722", "supported"},
		{"2026.05.20-2b5dd59", "supported"},
		{"2026.04.01-2b5dd59", "unsupported_older"},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			tool := &compatFakeTool{name: "fake", r: r}
			obj := declaredInstallationJSON(t, tool, &contract.Installation{Tool: "fake", Version: tc.version}, false)
			if got := obj["compat_status"]; got != tc.want {
				t.Errorf("compat_status = %v, want %q", got, tc.want)
			}
		})
	}
}

// A tool that declares no range, and a tool with no installation, send none
// of the compatibility fields.
func TestDeclarationSendsNoCompatibilityWithoutRangeOrInstallation(t *testing.T) {
	cases := map[string]map[string]any{
		"tool without a range": declaredInstallationJSON(t, &plainCompatTool{name: "plain"},
			&contract.Installation{Tool: "plain", Version: "1.0.0"}, false),
		"tool with a range but no installation": declaredInstallationJSON(t,
			&compatFakeTool{name: "fake", r: toolcompat.VersionRange{Min: "1.0.0", Max: "1.9.9"}}, nil, false),
	}
	for label, obj := range cases {
		for _, key := range []string{"tested_min_version", "tested_max_version", "compat_status"} {
			if _, ok := obj[key]; ok {
				t.Errorf("%s: unexpected key %q in %v", label, key, obj)
			}
		}
	}
}

// An excluded tool keeps the compatibility fields of its version, as it keeps
// the version itself.
func TestDeclarationExcludedToolKeepsCompatibility(t *testing.T) {
	tool := &compatFakeTool{name: "fake", r: toolcompat.VersionRange{Min: "1.0.0", Max: "1.9.9"}}
	obj := declaredInstallationJSON(t, tool, &contract.Installation{Tool: "fake", Version: "2.0.0"}, true)
	if obj["version"] != "2.0.0" {
		t.Fatalf("version = %v, want 2.0.0", obj["version"])
	}
	if got := obj["compat_status"]; got != "untested_newer" {
		t.Errorf("compat_status = %v, want %q", got, "untested_newer")
	}
}
