package domain

type AgreementFollowup struct {
	Step     SeatWaitStep
	Approver CrewMember
	Tell     []int64
	Former   []int64
	Wait     AgreementWait
}
