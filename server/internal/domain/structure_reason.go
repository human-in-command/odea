package domain

import (
	"fmt"
	"unicode/utf8"
)

const (
	StructureReasonMax       = 500
	StructureAnswerReasonMax = 4000
)

func CheckStructureReason(reason string) *Refusal {
	return checkStructureReasonLimit(reason, StructureReasonMax)
}

func CheckStructureAnswerReason(reason string) *Refusal {
	return checkStructureReasonLimit(reason, StructureAnswerReasonMax)
}

func checkStructureReasonLimit(reason string, limit int) *Refusal {
	if length := utf8.RuneCountInString(reason); length > limit {
		return planRefusal(PlanProblemReasonTooLong, "structure", "", "reason", fmt.Sprintf("The reason has %d characters, more than %d.", length, limit),
			fmt.Sprintf("Keep %d at most.", limit))
	}
	return nil
}
