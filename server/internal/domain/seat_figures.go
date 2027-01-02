package domain

type SeatFigures struct {
	Key      SeatKey
	Name     string
	Agents   int
	Waiting  int
	Current  PeriodFigures
	Previous PeriodFigures
}
