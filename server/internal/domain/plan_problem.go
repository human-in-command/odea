package domain

import "slices"

const planProblemDetail = "plan_problem"

type PlanProblem struct {
	Code         PlanProblemCode `json:"code"`
	OtherSeats   []SeatKey       `json:"other_seats,omitempty"`
	OtherThreads []PlanThreadKey `json:"other_threads,omitempty"`
}

func (r *Refusal) PlanProblem() (PlanProblem, bool) {
	problem, known := r.Details[planProblemDetail].(PlanProblem)
	return problem, known
}

func (r *Refusal) alsoNamingSeats(seats ...SeatKey) *Refusal {
	problem, _ := r.PlanProblem()
	problem.OtherSeats = slices.DeleteFunc(seats, func(seat SeatKey) bool { return seat == "" })
	return r.WithDetail(planProblemDetail, problem)
}

func (r *Refusal) alsoNamingThreads(threads ...PlanThreadKey) *Refusal {
	problem, _ := r.PlanProblem()
	problem.OtherThreads = threads
	return r.WithDetail(planProblemDetail, problem)
}
