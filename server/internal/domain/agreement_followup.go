package domain

type AgreementFollowup struct {
	Step     SeatWaitStep
	Approver CrewMember
	From     Seat
	Tell     []int64
	Former   []int64
	Wait     AgreementWait
}
