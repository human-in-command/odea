package domain

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func structureTextHelp(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../connector/grammar/shared.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared struct {
		Topics []struct {
			Name  string   `json:"name"`
			Lines []string `json:"lines"`
		} `json:"topics"`
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	for _, topic := range shared.Topics {
		if topic.Name == "structure-text" {
			return topic.Lines
		}
	}
	t.Fatal("odea help structure-text is missing")
	return nil
}

func TestTheStructureHelpIsExact(t *testing.T) {
	lines := structureTextHelp(t)
	start := slices.Index(lines, "Example:")
	if start < 0 {
		t.Fatal("the help gives no example")
	}
	example, refusal := ReadStructureText([]byte(strings.Join(lines[start+1:], "\n")))
	if refusal == nil {
		refusal = ValidateStructure(example)
	}
	if refusal != nil {
		t.Errorf("the example is refused: %s", refusal.Why)
	}
	told := strings.Join(lines[:start], "\n")
	for _, described := range []any{
		Structure{}, StructurePlan{}, Seat{}, SeatLevels{}, SeatThreadOpening{}, SeatThreadTemplate{}, PlanThread{}, PlanParticipant{}, PlanWakeup{}, PlanThreadEnd{},
	} {
		for field := range reflect.TypeOf(described).NumField() {
			name, _, _ := strings.Cut(reflect.TypeOf(described).Field(field).Tag.Get("json"), ",")
			if name != "layout" && !strings.Contains(told, name) {
				t.Errorf("the help does not name %q of %T", name, described)
			}
		}
	}
	for _, sentence := range []string{"not that it is an approval", "guides the agent and forbids nothing"} {
		if !strings.Contains(told, sentence) {
			t.Errorf("the help does not say %q", sentence)
		}
	}
}
