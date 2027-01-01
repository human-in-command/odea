package installation

import "testing"

func TestValidMachineName(t *testing.T) {
	for _, name := range []string{"demo", "host", "agora", "agora-2", "mon-agora", "a"} {
		if !ValidMachineName(name) {
			t.Errorf("%q refusé, attendu accepté", name)
		}
	}
	for _, name := range []string{"odea", "", "-x", "Demo", "a_b"} {
		if ValidMachineName(name) {
			t.Errorf("%q accepté, attendu refusé", name)
		}
	}
}
