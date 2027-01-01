package connector

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
)

func TestUnderConfirmedRoot(t *testing.T) {
	h := t.TempDir()
	confirmed, other := filepath.Join(h, "src"), filepath.Join(h, "ailleurs")
	for _, d := range []string{filepath.Join(confirmed, "ws", "sous"), other, filepath.Join(confirmed, "node_modules", "x")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	c := &Connector{}
	if c.UnderConfirmedRoot(filepath.Join(confirmed, "ws")) {
		t.Fatal("sans règles : jamais")
	}
	c.rules = &contract.Rules{Roots: []string{confirmed}, ToConfirm: []string{other}, Exclusions: []string{"node_modules"}}
	for d, expected := range map[string]bool{
		filepath.Join(confirmed, "ws"):                true,
		filepath.Join(confirmed, "ws", "sous"):        true,
		other:                                         false,
		filepath.Join(h, "absent"):                    false,
		filepath.Join(confirmed, "node_modules", "x"): false,
	} {
		if g := c.UnderConfirmedRoot(d); g != expected {
			t.Errorf("%s : %v, attendu %v", d, g, expected)
		}
	}
}
