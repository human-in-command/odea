package apiv3

import "slices"

type StructureOriginConstraint string

const (
	StructureOriginConstraintPlace          StructureOriginConstraint = "place"
	StructureOriginConstraintBrief          StructureOriginConstraint = "brief"
	StructureOriginConstraintLevels         StructureOriginConstraint = "levels"
	StructureOriginConstraintHeldBy         StructureOriginConstraint = "held_by"
	StructureOriginConstraintReinforcement  StructureOriginConstraint = "reinforce_at"
	StructureOriginConstraintSessionsUnder  StructureOriginConstraint = "sessions_under"
	StructureOriginConstraintOpensThreads   StructureOriginConstraint = "opens_threads"
	StructureOriginConstraintQuestionsOwner StructureOriginConstraint = "questions_owner"
	StructureOriginConstraintAnswerWithin   StructureOriginConstraint = "answer_within"
	StructureOriginConstraintSessionsEnd    StructureOriginConstraint = "sessions_end"
	StructureOriginConstraintGoal           StructureOriginConstraint = "goal"
	StructureOriginConstraintParticipants   StructureOriginConstraint = "participants"
	StructureOriginConstraintWokenByAll     StructureOriginConstraint = "woken_by_all"
	StructureOriginConstraintWakeups        StructureOriginConstraint = "wakeups"
	StructureOriginConstraintDocuments      StructureOriginConstraint = "documents"
	StructureOriginConstraintEnd            StructureOriginConstraint = "end"
)

func AllStructureOriginConstraints() []StructureOriginConstraint {
	return []StructureOriginConstraint{
		StructureOriginConstraintPlace, StructureOriginConstraintBrief, StructureOriginConstraintLevels, StructureOriginConstraintHeldBy,
		StructureOriginConstraintReinforcement, StructureOriginConstraintSessionsUnder, StructureOriginConstraintOpensThreads,
		StructureOriginConstraintQuestionsOwner, StructureOriginConstraintAnswerWithin, StructureOriginConstraintSessionsEnd,
		StructureOriginConstraintGoal, StructureOriginConstraintParticipants, StructureOriginConstraintWokenByAll,
		StructureOriginConstraintWakeups, StructureOriginConstraintDocuments, StructureOriginConstraintEnd,
	}
}

func (constraint StructureOriginConstraint) Valid() bool {
	return slices.Contains(AllStructureOriginConstraints(), constraint)
}
