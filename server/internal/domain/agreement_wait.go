package domain

type AgreementWait struct {
	SeatWait
	Agreement CrewAgreement
	Told      []int64
}
