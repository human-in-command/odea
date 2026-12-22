package claude

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

// The background service of Claude Code may live in the scope of the first
// launch and carries every session of the machine: ending one session only ever
// runs the tool's own stop command.
func TestTerminateOnlyRunsTheToolsStop(t *testing.T) {
	c, cli := bench510(t)
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1", Folder: "/d", Binary: "/bin/claude"}
	if _, err := c.Terminate(contract.TerminateTarget{Job: "abcdef12", Binary: "/bin/claude", StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if len(cli.cmds) != 1 || strings.Join(cli.cmds[0], " ") != "/bin/claude stop abcdef12" {
		t.Errorf("commands: %v", cli.cmds)
	}
}

// And the package has no way to stop a scope: none of the gestures that do it
// may be named here.
func TestNoScopeIsEverStoppedHere(t *testing.T) {
	forbidden := map[string]bool{"SystemScopes": true, "Scopes": true, "EndScopes": true, "Systemctl": true,
		"StopLeftovers": true}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		read++
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && forbidden[id.Name] {
				t.Errorf("%s names %s: a Claude Code session never ends by stopping a scope", e.Name(), id.Name)
			}
			return true
		})
	}
	if read == 0 {
		t.Fatal("no source read")
	}
}
