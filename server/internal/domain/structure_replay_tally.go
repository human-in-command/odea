package domain

import "slices"

type replayTallyKey struct {
	gesture StructureGestureKind
	verdict StructureVerdict
	reason  StructureAnswerReason
	ground  StructureGround
}

type replayTally map[replayTallyKey]*StructureReplayAnswer

func (tally replayTally) add(recorded RecordedGesture, answer StructureAnswer) {
	key := replayTallyKey{recorded.Kind, answer.Verdict, answer.Reason, answer.Ground}
	counted := tally[key]
	if counted == nil {
		counted = &StructureReplayAnswer{Gesture: key.gesture, Verdict: key.verdict, Reason: key.reason, Ground: key.ground}
		tally[key] = counted
	}
	counted.Count++
	if answer.Verdict != StructureVerdictYes && len(counted.Examples) < StructureReplayExamplesMax {
		counted.Examples = append(counted.Examples, StructureReplayExample{At: recorded.At, Thread: recorded.Thread, Why: answer.Why})
	}
}

func (tally replayTally) sorted() []StructureReplayAnswer {
	answers := make([]StructureReplayAnswer, 0, len(tally))
	for _, counted := range tally {
		answers = append(answers, *counted)
	}
	slices.SortFunc(answers, compareReplayAnswers)
	return answers
}
