package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

func WriteStructureText(structure Structure) ([]byte, error) {
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(structure); err != nil {
		return nil, fmt.Errorf("write the text of a structure: %w", err)
	}
	return text.Bytes(), nil
}

func ReadStructureText(text []byte) (Structure, *Refusal) {
	var structure Structure
	if refusal := readStructureJSON(text, &structure); refusal != nil {
		return Structure{}, refusal
	}
	structure.Plan.fillDefaults()
	return structure, nil
}

func ReadStructurePlan(text []byte) (StructurePlan, *Refusal) {
	var plan StructurePlan
	if refusal := readStructureJSON(text, &plan); refusal != nil {
		return StructurePlan{}, refusal
	}
	plan.fillDefaults()
	return plan, nil
}

func (plan *StructurePlan) fillDefaults() {
	if plan.Seats == nil {
		plan.Seats = []Seat{}
	}
	for index := range plan.Seats {
		if plan.Seats[index].AnswerWithin == 0 {
			plan.Seats[index].AnswerWithin = SeatAnswerWithinDefault
		}
	}
	for _, list := range [][]PlanThread{plan.Threads, plan.Templates} {
		for index := range list {
			list[index].fillLists()
		}
	}
}

func (thread *PlanThread) fillLists() {
	if thread.Participants == nil {
		thread.Participants = []PlanParticipant{}
	}
	for index := range thread.Wakeups {
		if thread.Wakeups[index].Seats == nil {
			thread.Wakeups[index].Seats = []SeatKey{}
		}
	}
}

func readStructureJSON[T Structure | StructurePlan](text []byte, target *T) *Refusal {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return structureTextRefusal(err.Error())
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return structureTextRefusal("something follows the structure")
	}
	return nil
}

func structureTextRefusal(problem string) *Refusal {
	return planRefusal(PlanProblemTextUnreadable, "structure", "", "text", "The text of the structure cannot be read: "+problem+".",
		"Give one structure as JSON, with the fields of its text form only.")
}
