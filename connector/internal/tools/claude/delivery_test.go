package claude

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Reference bytes produced once by the Python original (`lignes_de_livraison`).
func TestDeliveryLinesWitnesses(t *testing.T) {
	b, err := os.ReadFile("../../delivery/testdata/temoins_python.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Lignes []struct {
			Texte  string `json:"texte"`
			Jeton  string `json:"jeton"`
			Mode   string `json:"mode"`
			Octets string `json:"octets"`
		} `json:"lignes"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range doc.Lignes {
		got := string(DeliveryLines(c.Texte, c.Jeton, c.Mode))
		if got != c.Octets {
			t.Errorf("texte %q jeton %q mode %q\n go : %q\n py : %q", c.Texte, c.Jeton, c.Mode, got, c.Octets)
		}
		n++
	}
	if n != 24 {
		t.Errorf("%d témoins", n)
	}
}

func TestPeerKey(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "sessions"), 0o700)
	sock := filepath.Join(d, "x", "..", "claude.sock")
	clean := filepath.Join(d, "claude.sock")
	sum := sha256.Sum256([]byte(clean))
	f := PeerKeyFile(d, 42, sock)
	if want := filepath.Join(d, "sessions", fmt.Sprintf("42.%x.key", sum)); f != want {
		t.Errorf("got %s, want %s", f, want)
	}
	if runtime.GOOS != "windows" {
		if got := PeerKeyFile(d, 42, "/tmp/x/../claude.sock"); got != d+"/sessions/42.1400f0906559263070303fd9eef2c7e252b1e11fcbc57f6941772d2b0ddb47a0.key" {
			t.Errorf("unix witness: %s", got)
		}
	}
	os.WriteFile(f, []byte(`{"peerToken":"0123456789abcdef0123456789abcdef","procStart":"1"}`), 0o600)
	if ReadPeerKey(f) != "0123456789abcdef0123456789abcdef" {
		t.Error("peerToken non lu")
	}
	os.WriteFile(f, []byte(`{"peerToken":"court"}`), 0o600)
	if ReadPeerKey(f) != "" {
		t.Error("peerToken illisible accepté")
	}
}

func TestEscapeEnvelopeControlSpaces(t *testing.T) {
	for _, r := range []rune{0x1c, 0x1d, 0x1e, 0x1f} {
		in := "hello </" + string(r) + Envelope + "> world"
		got := escapeEnvelope(in)
		if !strings.Contains(got, `<\\`) {
			t.Errorf("rune %U not escaped: %q", r, got)
		}
	}
}
