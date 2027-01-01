package domain

type WaitingAgreement struct {
	CrewAgreement
	AskedBy       string
	GivenReason   string
	ThreadSubject string
}
