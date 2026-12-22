package session

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// TestUISessionItemCarriesIdentityProofOnly proves the wire of a session row:
// identity_proof is the closed value of its binding, and no secret hash key or
// value is part of the row.
func TestUISessionItemCarriesIdentityProofOnly(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		bound bool
		want  string
	}{
		"bound to its own secret": {true, "session_secret"},
		"machine token alone":     {false, "machine_token"},
	}
	for name, c := range cases {
		item := uiSessionItem{IdentityProof: domain.SessionIdentityProofOf(c.bound)}
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatalf("%s: encode row: %v", name, err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatalf("%s: decode row: %v", name, err)
		}
		if got := fields["identity_proof"]; got != c.want {
			t.Errorf("%s: identity_proof = %v, want %q", name, got, c.want)
		}
		if strings.Contains(string(raw), "secret_hash") || strings.Contains(string(raw), "SecretHash") {
			t.Errorf("%s: the row carries a secret hash key: %s", name, raw)
		}
	}
}
