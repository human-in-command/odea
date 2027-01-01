package domain

type PlanThreadConstraint string

const (
	PlanThreadConstraintGoal         PlanThreadConstraint = "goal"
	PlanThreadConstraintParticipants PlanThreadConstraint = "participants"
	PlanThreadConstraintWokenByAll   PlanThreadConstraint = "woken_by_all"
	PlanThreadConstraintWakeups      PlanThreadConstraint = "wakeups"
	PlanThreadConstraintDocuments    PlanThreadConstraint = "documents"
	PlanThreadConstraintEnd          PlanThreadConstraint = "end"
)

func AllPlanThreadConstraints() []PlanThreadConstraint {
	return []PlanThreadConstraint{PlanThreadConstraintGoal, PlanThreadConstraintParticipants, PlanThreadConstraintWokenByAll, PlanThreadConstraintWakeups, PlanThreadConstraintDocuments, PlanThreadConstraintEnd}
}

func (value PlanThreadConstraint) Valid() bool { return inList(value, AllPlanThreadConstraints()) }
