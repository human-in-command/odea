package orchestration

import (
	"testing"

	"odea/server/internal/domain"
)

func TestConnectorConfigIgnoresDetectedChoices(t *testing.T) {
	t.Parallel()

	base := []domain.InventoryChoice{
		{Kind: "tool", Key: "claude-code", State: "confirmed"},
		{Kind: "root", Key: "/srv/work", State: "confirmed"},
		{Kind: "repository", Key: "/srv/work/approved", State: "confirmed"},
		{Kind: "repository", Key: "/srv/work/blocked", State: "excluded"},
		{Kind: "global_mcp", Key: "host-notify", State: "confirmed"},
	}
	withDetected := append(append([]domain.InventoryChoice(nil), base...),
		domain.InventoryChoice{Kind: "repository", Key: "/srv/work/proposed", State: "detected"},
	)

	if v1, v2 := connectorConfigVersion(base), connectorConfigVersion(withDetected); v1 != v2 {
		t.Fatalf("connectorConfigVersion changed with detected choice: %q vs %q", v1, v2)
	}
	decided := decidedInventoryChoices(withDetected)
	if len(decided) != len(base) {
		t.Fatalf("decidedInventoryChoices len = %d, want %d", len(decided), len(base))
	}
	for _, c := range decided {
		if normalizeChoiceState(c.State) == "detected" {
			t.Fatalf("detected choice leaked into decidedInventoryChoices: %+v", c)
		}
	}
}
