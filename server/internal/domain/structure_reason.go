package domain

import (
	"fmt"
	"unicode/utf8"
)

const StructureReasonMax = 500

func CheckStructureReason(reason string) *Refusal {
	if length := utf8.RuneCountInString(reason); length > StructureReasonMax {
		return planRefusal(PlanProblemReasonTooLong, "structure", "", "reason", fmt.Sprintf("The reason has %d characters, more than %d.", length, StructureReasonMax),
			fmt.Sprintf("Keep %d at most.", StructureReasonMax))
	}
	return nil
}
