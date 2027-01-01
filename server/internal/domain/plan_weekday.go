package domain

type PlanWeekday string

const (
	PlanMonday    PlanWeekday = "mon"
	PlanTuesday   PlanWeekday = "tue"
	PlanWednesday PlanWeekday = "wed"
	PlanThursday  PlanWeekday = "thu"
	PlanFriday    PlanWeekday = "fri"
	PlanSaturday  PlanWeekday = "sat"
	PlanSunday    PlanWeekday = "sun"
)

func AllPlanWeekdays() []PlanWeekday {
	return []PlanWeekday{PlanMonday, PlanTuesday, PlanWednesday, PlanThursday, PlanFriday, PlanSaturday, PlanSunday}
}

func (value PlanWeekday) Valid() bool { return inList(value, AllPlanWeekdays()) }
