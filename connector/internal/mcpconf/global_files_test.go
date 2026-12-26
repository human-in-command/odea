package mcpconf

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestReadGlobalServerNamesFollowsTheFileFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "global.json")
	writeFile(t, path, `{"mcp":{"on":{},"disabled":{"disabled":true},"unticked":{"enabled":false}}}`)
	for format, want := range map[GlobalFormat][]string{
		FormatDisabledKey: {"on", "unticked"},
		FormatEnabledKey:  {"disabled", "on"},
		FormatEveryEntry:  {"disabled", "on", "unticked"},
	} {
		got, err := ReadGlobalServerNames(GlobalFile{Path: path, KeyPath: []string{"mcp"}, Format: format})
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("format %d: got %v, %v; want %v", format, got, err, want)
		}
	}
}

func TestReadGlobalServerNamesAcceptsCommentsOnlyWhereTheToolDoes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "global.jsonc")
	writeFile(t, path, `{
  // line comment
  "mcp": {
    /* block */ "a": {"url": "https://example.invalid/x,}//y", "note": "\"/*",},
  },
}`)
	f := GlobalFile{Path: path, KeyPath: []string{"mcp"}, Comments: true}
	if got, err := ReadGlobalServerNames(f); err != nil || !slices.Equal(got, []string{"a"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	f.Comments = false
	if _, err := ReadGlobalServerNames(f); err == nil {
		t.Fatal("strict JSON must refuse comments")
	}
}

func TestReadGlobalServerNamesBoundsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "global.json")
	writeFile(t, path, `{"mcpServers":{"a":{}}}`)
	f := GlobalFile{Path: path, KeyPath: []string{"mcpServers"}, MaxBytes: 4}
	if _, err := ReadGlobalServerNames(f); err == nil {
		t.Fatal("a file above its bound must be refused")
	}
}

func TestGlobalAllowlistUnionsWiredAndLocal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "global.json")
	writeFile(t, path, `{"mcpServers":{"a":{},"b":{}}}`)
	files := []GlobalFile{{Path: path, KeyPath: []string{"mcpServers"}}}
	var allowlist GlobalAllowlist
	if err := allowlist.Audit(nil, files); err != nil {
		t.Fatalf("no list: audit off, got %v", err)
	}
	allowlist.WireAllowedGlobalMCPs([]string{"a"})
	if err := allowlist.Audit(nil, files); err == nil {
		t.Fatal("b is in neither list")
	}
	if err := allowlist.Audit(&[]string{"b"}, files); err != nil {
		t.Fatalf("union wins: %v", err)
	}
}
