package apiv3

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func fixedSecret(t *testing.T) SessionSecret {
	t.Helper()
	s, err := GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{7}, SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionSecretClosedLists(t *testing.T) {
	t.Parallel()
	if got := fmt.Sprint(AllSessionIdentityProofs()); got != "[machine_token session_secret]" {
		t.Fatalf("identity proofs = %s", got)
	}
	if got := fmt.Sprint(AllSessionSecretOutcomes()); got != "[none adopted kept]" {
		t.Fatalf("outcomes = %s", got)
	}
	if SessionSecretHeader != "X-Odea-Session-Secret" {
		t.Fatalf("header = %q", SessionSecretHeader)
	}
}

func TestGenerateSessionSecretIsWellFormed(t *testing.T) {
	t.Parallel()
	s := fixedSecret(t)
	if len(s.Reveal()) != SessionSecretLength {
		t.Fatalf("length = %d", len(s.Reveal()))
	}
	parsed, err := ParseSessionSecret(s.Reveal())
	if err != nil || parsed != s {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err := GenerateSessionSecret(bytes.NewReader([]byte{1, 2})); err == nil {
		t.Fatal("a short reader must fail")
	}
}

func TestParseSessionSecretRefusals(t *testing.T) {
	t.Parallel()
	valid := fixedSecret(t).Reveal()
	cases := map[string]string{
		"empty":         "",
		"too short":     valid[:42],
		"too long":      valid + "A",
		"padded":        valid[:42] + "=",
		"bad alphabet":  valid[:42] + "+",
		"standard char": valid[:41] + "/A",
		"space":         valid[:42] + " ",
		// 43 chars decode to 32 bytes plus 4 spare bits: the last char must keep them zero.
		"non canonical": strings.Repeat("A", 42) + "B",
	}
	for name, raw := range cases {
		if _, err := ParseSessionSecret(raw); !errors.Is(err, ErrInvalidSessionSecret) {
			t.Errorf("%s: err = %v", name, err)
		} else if strings.Contains(err.Error(), raw) && raw != "" {
			t.Errorf("%s: error carries the value", name)
		}
	}
}

func TestSessionSecretHash(t *testing.T) {
	t.Parallel()
	s := fixedSecret(t)
	h := s.Hash()
	if len(h) != SessionSecretHashLength || h != strings.ToLower(h) {
		t.Fatalf("hash = %q", h)
	}
	if h != s.Hash() {
		t.Fatal("hash must be deterministic")
	}
	other, err := GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{8}, SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if other.Hash() == h {
		t.Fatal("different secrets must hash differently")
	}
}

func TestSessionSecretNeverPrints(t *testing.T) {
	t.Parallel()
	s := fixedSecret(t)
	raw := s.Reveal()
	var plain bytes.Buffer
	var structured bytes.Buffer
	slog.New(slog.NewTextHandler(&plain, nil)).Info("x", "secret", s, "group", slog.Group("g", "s", s))
	slog.New(slog.NewJSONHandler(&structured, nil)).Info("x", "secret", s)
	type holder struct{ Secret SessionSecret }
	outputs := []string{
		fmt.Sprint(s), fmt.Sprintf("%v", s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s),
		fmt.Sprintf("%s", s), fmt.Sprintf("%q", s), fmt.Sprintf("%x", s), fmt.Sprintf("%d", s),
		fmt.Sprintf("%v", holder{s}), fmt.Sprintf("%+v", &holder{s}), fmt.Sprintf("%#v", holder{s}),
		fmt.Sprintf("%v", []SessionSecret{s}), fmt.Sprintf("%v", map[string]SessionSecret{"k": s}),
		fmt.Errorf("call failed: %w", errors.New(fmt.Sprint(s))).Error(),
		plain.String(), structured.String(),
	}
	for i, out := range outputs {
		if strings.Contains(out, raw) {
			t.Errorf("output %d leaks the secret: %s", i, out)
		}
	}
}

func TestSessionSecretJSONKeepsWireValue(t *testing.T) {
	t.Parallel()
	s := fixedSecret(t)
	body, err := json.Marshal(struct {
		Secret SessionSecret `json:"session_secret"`
	}{s})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), s.Reveal()) {
		t.Fatalf("the wire form must carry the value: %s", body)
	}
	var back struct {
		Secret SessionSecret `json:"session_secret"`
	}
	if err := json.Unmarshal(body, &back); err != nil || back.Secret != s {
		t.Fatalf("round trip: %v", err)
	}
}

func TestSessionSecretRefusalCodes(t *testing.T) {
	t.Parallel()
	codes := []RefusalCode{CodeSessionSecretRequired, CodeSessionSecretInvalid, CodeSessionProofRequired}
	seen := map[RefusalCode]bool{}
	for _, c := range codes {
		if seen[c] || c == "" {
			t.Fatalf("code %q is empty or duplicated", c)
		}
		seen[c] = true
	}
	if CodeSessionSecretRequired != "session_secret_required" ||
		CodeSessionSecretInvalid != "session_secret_invalid" ||
		CodeSessionProofRequired != "session_proof_required" {
		t.Fatal("refusal code values are part of the contract")
	}
}
