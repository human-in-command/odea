package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func ValidateStructure(structure Structure) *Refusal {
	return reviewStructure(structure).first
}

func CheckStructureDraft(structure Structure) *Refusal {
	return reviewStructure(structure).wrong
}

func reviewStructure(structure Structure) planProblems {
	var problems planProblems
	if !isFilledLine(structure.Name, StructureNameMax) {
		problems.addWrong(planRefusal(PlanProblemStructureName, "structure", "", "name", "The name of the structure is empty, too long or on several lines.",
			"Give a name on one line, 100 characters at most."))
	}
	if !isFilledLine(structure.Purpose, StructurePurposeMax) {
		problems.add(planRefusal(PlanProblemStructurePurpose, "structure", "", "purpose", "What the structure is for is empty, too long or on several lines.",
			"Say it on one line, 300 characters at most."), !isLineWithin(structure.Purpose, StructurePurposeMax))
	}
	reviewStructurePlan(&problems, structure.Plan)
	return problems
}

func isFilledLine(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && isLineWithin(text, limit)
}

func isLineWithin(text string, limit int) bool {
	breaks := func(char rune) bool { return unicode.IsControl(char) || char == '\u2028' || char == '\u2029' }
	return utf8.RuneCountInString(text) <= limit && strings.IndexFunc(text, breaks) < 0
}

func isPlanKey(raw string) bool {
	key, ok := NormalizeSpaceKey(raw)
	return ok && key == raw
}

func planRefusal(code PlanProblemCode, resource, key, field, why, whatToDo string) *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, why, whatToDo,
		apiv3.FieldProblem{Name: field, Problem: why}).WithResource(resource, key).
		WithDetail(planProblemDetail, PlanProblem{Code: code})
}
