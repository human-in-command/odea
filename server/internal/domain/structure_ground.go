package domain

type StructureGround struct {
	Seat   SeatConstraint
	Thread PlanThreadConstraint
}

func (ground StructureGround) String() string {
	switch {
	case ground.Seat != "":
		return "seat " + string(ground.Seat)
	case ground.Thread != "":
		return "thread " + string(ground.Thread)
	}
	return ""
}

func onSeat(constraint SeatConstraint) StructureGround { return StructureGround{Seat: constraint} }

func onThread(constraint PlanThreadConstraint) StructureGround {
	return StructureGround{Thread: constraint}
}
