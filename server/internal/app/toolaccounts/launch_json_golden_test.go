package toolaccounts

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type goldenLevels struct {
	toolaccountsports.OrchestrationLevelRepository
	snapshot []byte
}

func (g *goldenLevels) RecordArbitrationDecision(_ context.Context, e domain.ArbitrationAuditEntry) error {
	g.snapshot = e.QuotaSnapshot
	return nil
}

func TestGoldenArbitrationSnapshot(t *testing.T) {
	filling, pace := 0.5, 1.25
	for name, c := range map[string]struct {
		choice domain.ArbitrationChoice
		want   string
	}{
		"measured": {
			domain.ArbitrationChoice{Filling: &filling, Pace: &pace, Model: domain.AvailableModel{Account: "anthropic", Rank: 2, Effort: "high"}},
			`{"chosen_rank":2,"effort":"high","filling":0.5,"pace":1.25,"provider":"anthropic","rank":1,"zdr_required":true}`,
		},
		"unknown values": {
			domain.ArbitrationChoice{},
			`{"chosen_rank":0,"effort":"","filling":null,"pace":null,"provider":"","rank":1,"zdr_required":true}`,
		},
	} {
		levels := &goldenLevels{}
		s := &Service{stores: Stores{Levels: levels}}
		s.recordArbitration(context.Background(), 1, 1, &c.choice, "r", true, "")
		if string(levels.snapshot) != c.want {
			t.Errorf("%s: snapshot = %s, want %s", name, levels.snapshot, c.want)
		}
	}
}
