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
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&structure); err != nil {
		return Structure{}, structureTextRefusal(err.Error())
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Structure{}, structureTextRefusal("something follows the structure")
	}
	for index := range structure.Plan.Seats {
		if structure.Plan.Seats[index].AnswerWithin == 0 {
			structure.Plan.Seats[index].AnswerWithin = SeatAnswerWithinDefault
		}
	}
	return structure, nil
}

func structureTextRefusal(problem string) *Refusal {
	return planRefusal("structure", "", "text", "The text of the structure cannot be read: "+problem+".",
		"Give one structure as JSON, with the fields of its text form only.")
}
