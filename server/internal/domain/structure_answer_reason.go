package domain

type StructureAnswerReason string

const (
	StructureReasonForeseen     StructureAnswerReason = "foreseen"
	StructureReasonNeverRefused StructureAnswerReason = "never_refused"
	StructureReasonNotConcerned StructureAnswerReason = "not_concerned"
	StructureReasonNotForeseen  StructureAnswerReason = "not_foreseen"
	StructureReasonForbidden    StructureAnswerReason = "forbidden"
	StructureReasonLimitReached StructureAnswerReason = "limit_reached"
	StructureReasonOutside      StructureAnswerReason = "outside"
	StructureReasonCrewPaused   StructureAnswerReason = "crew_paused"
)

func AllStructureAnswerReasons() []StructureAnswerReason {
	return []StructureAnswerReason{
		StructureReasonForeseen, StructureReasonNeverRefused, StructureReasonNotConcerned, StructureReasonNotForeseen,
		StructureReasonForbidden, StructureReasonLimitReached, StructureReasonOutside, StructureReasonCrewPaused,
	}
}

func (value StructureAnswerReason) Valid() bool { return inList(value, AllStructureAnswerReasons()) }
