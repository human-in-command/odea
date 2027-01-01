package domain

const heldSeatsDetail = "held_seats"

type StructureRefusalDetails struct {
	PlanProblem *PlanProblem    `json:"plan_problem,omitempty"`
	HeldSeats   []CrewHeldSeats `json:"held_seats,omitempty"`
}
