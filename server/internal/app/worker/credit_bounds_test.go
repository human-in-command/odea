package worker

import (
	"testing"

	"odea/server/internal/domain"
)

func TestACreditSwitchStaysWithinTheLevelsOfItsSeat(t *testing.T) {
	inst := domain.Installation{ID: 1, Tool: "gemini"}
	model := domain.AvailableModel{ID: "gemini-4-hydrogen-medium", Tool: "gemini"}
	level := domain.CognitiveLevel(domain.ResolveSessionLevel("gemini", model.ID, "", nil, nil))
	pick := func(int) (*domain.Installation, domain.AvailableModel) { return &inst, model }
	for name, tc := range map[string]struct {
		levels   domain.SeatLevels
		switches bool
		want     domain.CognitiveLevel
	}{
		"no bounds":       {switches: true},
		"within the seat": {levels: domain.SeatLevels{Lowest: level, Highest: level}, switches: true, want: level},
		"above the seat":  {levels: domain.SeatLevels{Highest: domain.CognitiveLevelBasic}},
	} {
		got, _, obtained := pickWithinSeat(tc.levels, domain.StandardRank, "", &creditFailoverInputs{}, pick)
		if (got != nil) != tc.switches || domain.CognitiveLevel(obtained) != tc.want {
			t.Errorf("%s: installation %v, level %q", name, got, obtained)
		}
	}
}
