package domain

type StructureSeatLoad struct {
	Seat    SeatKey
	Holders []SeatHolderLoad
}
