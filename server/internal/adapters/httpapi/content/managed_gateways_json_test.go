package content

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestManagedGatewaysJSONCarriesNoSecret(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	tokenHash := "secret-token-hash"
	raw, err := json.Marshal(managedGatewaysToJSON([]domain.ManagedGateway{{
		GatewayRecord: domain.GatewayRecord{
			ID: 1, Name: "Visitor", Salt: "secret-salt", CodeHash: "secret-code-hash",
			TokenHash: &tokenHash, ExpiresAt: now.Add(time.Hour),
		},
		ThreadSubject: "A thread",
	}}, now))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret") || !strings.Contains(string(raw), `"state":"to_activate"`) {
		t.Fatalf("overview json = %s", raw)
	}
}
