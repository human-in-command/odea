package domain

type PlanThreadEndKind string

const (
	PlanThreadEndsNever       PlanThreadEndKind = "never"
	PlanThreadEndsFreely      PlanThreadEndKind = "freely"
	PlanThreadEndsAfterAnswer PlanThreadEndKind = "after_answer"
)

func AllPlanThreadEndKinds() []PlanThreadEndKind {
	return []PlanThreadEndKind{PlanThreadEndsNever, PlanThreadEndsFreely, PlanThreadEndsAfterAnswer}
}

func (value PlanThreadEndKind) Valid() bool { return inList(value, AllPlanThreadEndKinds()) }
