package domain

import (
	"cmp"
	"slices"
)

func compareReplayAnswers(left, right StructureReplayAnswer) int {
	rank := func(answer StructureReplayAnswer) int {
		return slices.Index([]StructureVerdict{StructureVerdictNo, StructureVerdictAgreement, StructureVerdictYes}, answer.Verdict)
	}
	return cmp.Or(
		cmp.Compare(rank(left), rank(right)), cmp.Compare(right.Count, left.Count),
		cmp.Compare(left.Ground.String(), right.Ground.String()),
		cmp.Compare(left.Gesture, right.Gesture), cmp.Compare(left.Reason, right.Reason),
	)
}
