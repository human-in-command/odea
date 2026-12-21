package claude

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The bytes put onto the messaging socket, reference values produced once by the
// Python `lignes_de_livraison` (auth, envelope, escaping, ASCII).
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
	os.MkdirAll(d+"/sessions", 0o700)
	f := PeerKeyFile(d, 42, "/tmp/x/../claude.sock")
	// sha256("/tmp/claude.sock"): the normalized absolute path
	if want := d + "/sessions/42.1400f0906559263070303fd9eef2c7e252b1e11fcbc57f6941772d2b0ddb47a0.key"; f != want {
		t.Errorf("%s", f)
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
