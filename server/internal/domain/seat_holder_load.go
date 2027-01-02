package domain

type SeatHolderLoad struct {
	Session      string
	OpenRequests int
	Load         WelcomeSeatLoad
}
