package domain

type SeatWake struct {
	ByAll   bool
	ForSeat bool
}

func (participation CrewParticipation) holdsStandingSeat() bool {
	return participation.Kind == StructureObjectThread && participation.IsOfOwner && participation.Seat != ""
}

func (plan StructurePlan) WakeOf(participation CrewParticipation, sessionsOfSeat int) SeatWake {
	isWoken := plan.WakesByAll(participation)
	isShared := participation.holdsStandingSeat() && sessionsOfSeat > 1
	return SeatWake{ByAll: isWoken && !isShared, ForSeat: isWoken && isShared}
}
