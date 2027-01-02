package domain

type PlanWakeupsChange struct {
	KeepIDs []int64
	StopIDs []int64
	Create  []Wakeup
}
