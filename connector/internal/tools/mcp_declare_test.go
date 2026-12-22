package tools

import (
	"testing"

	"odea/connector/internal/contract"
)

// Every adapter that launches sessions declares its MCP modes from the closed
// lists; global files are listed exactly by the tools whose scope is auditable.
func TestLaunchingAdaptersDeclareMCPModes(t *testing.T) {
	for _, o := range all(t) {
		if _, launches := o.(contract.Launches); !launches {
			continue
		}
		d, ok := o.(contract.MCPDeclarer)
		if !ok {
			t.Errorf("%s launches without declaring its MCP modes", o.Name())
			continue
		}
		mode, scope := d.MCPModes()
		if !mode.Valid() || !scope.Valid() {
			t.Errorf("%s: unknown mode %q or scope %q", o.Name(), mode, scope)
		}
		files := d.GlobalMCPFiles()
		if (scope == "auditable") != (len(files) > 0) {
			t.Errorf("%s: scope %q with %d global files", o.Name(), scope, len(files))
		}
		for _, f := range files {
			// The audit skips a file that says neither where its servers are
			// nor how to read them.
			if f.Path == "" || (len(f.KeyPath) == 0 && f.Names == nil) {
				t.Errorf("%s: incomplete global file %+v", o.Name(), f)
			}
		}
	}
}
