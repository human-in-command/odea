package mcpconf

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeSecret stands for any value of a server entry: it must never leave.
const fakeSecret = "FAKE-SECRET-0123456789"

func TestReadGlobalServerNamesReadsEveryTOMLForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	f := GlobalFile{Path: path, KeyPath: []string{"mcp_servers"}, Syntax: SyntaxTOML, Format: FormatEnabledKey}
	for body, want := range map[string][]string{
		"[mcp_servers.a]\ncommand='x'\n[mcp_servers.\"b.c\"]\nenabled=false\n":     {"a"},
		"mcp_servers = { a = { command = 'x' }, b = { enabled = true } }\n":        {"a", "b"},
		"mcp_servers.a.command = 'x'\nmcp_servers.b.env.TOKEN = 'y'\n":             {"a", "b"},
		"# [mcp_servers.commented]\nmodel = '''\n[mcp_servers.in_a_string]\n'''\n": nil,
	} {
		writeFile(t, path, body)
		if got, err := ReadGlobalServerNames(f); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %v, %v; want %v", body, got, err, want)
		}
	}
}

func TestReadGlobalServerNamesReadsANamedList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[[mcp_servers]]\nname='b'\n[[mcp_servers]]\nname='a'\n[[mcp_servers]]\nname='off'\ndisabled=true\n")
	f := GlobalFile{Path: path, KeyPath: []string{"mcp_servers"}, NameKey: "name", Syntax: SyntaxTOML,
		Format: FormatDisabledKey}
	if got, err := ReadGlobalServerNames(f); err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	f.Off = []string{"a"}
	if got, err := ReadGlobalServerNames(f); err != nil || !slices.Equal(got, []string{"b"}) {
		t.Fatalf("switched off elsewhere: got %v, %v", got, err)
	}
	writeFile(t, path, "[[mcp_servers]]\ncommand='"+fakeSecret+"'\n")
	if _, err := ReadGlobalServerNames(f); err == nil || strings.Contains(err.Error(), fakeSecret) {
		t.Fatalf("an entry without a name is unreadable, without its values: %v", err)
	}
}

func TestUnreadableGlobalFileIsRefusedOnlyWhenAuditedAndQuotesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[mcp_servers.a]\nenv = { TOKEN = \""+fakeSecret+"\n")
	files := []GlobalFile{{Path: path, KeyPath: []string{"mcp_servers"}, Syntax: SyntaxTOML}}
	if err := CheckGlobalFiles(files, nil); err != nil {
		t.Fatalf("audit off: %v", err)
	}
	err := CheckGlobalFiles(files, []string{"a"})
	if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), fakeSecret) {
		t.Fatalf("want a refusal naming the file and quoting nothing, got %v", err)
	}
}
