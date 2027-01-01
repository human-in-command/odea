package domain

type SeatConstraint string

const (
	SeatConstraintPlace          SeatConstraint = "place"
	SeatConstraintBrief          SeatConstraint = "brief"
	SeatConstraintLevels         SeatConstraint = "levels"
	SeatConstraintHeldBy         SeatConstraint = "held_by"
	SeatConstraintReinforcement  SeatConstraint = "reinforce_at"
	SeatConstraintSessionsUnder  SeatConstraint = "sessions_under"
	SeatConstraintOpensThreads   SeatConstraint = "opens_threads"
	SeatConstraintQuestionsOwner SeatConstraint = "questions_owner"
	SeatConstraintAnswerWithin   SeatConstraint = "answer_within"
	SeatConstraintSessionsEnd    SeatConstraint = "sessions_end"
)

func AllSeatConstraints() []SeatConstraint {
	return []SeatConstraint{SeatConstraintPlace, SeatConstraintBrief, SeatConstraintLevels, SeatConstraintHeldBy, SeatConstraintReinforcement, SeatConstraintSessionsUnder, SeatConstraintOpensThreads, SeatConstraintQuestionsOwner, SeatConstraintAnswerWithin, SeatConstraintSessionsEnd}
}

func (value SeatConstraint) Valid() bool { return inList(value, AllSeatConstraints()) }
