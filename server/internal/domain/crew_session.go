package domain

type CrewSession struct {
	Lineage    int64
	Seat       SeatKey
	Under      SeatKey
	LaunchedBy int64
	Level      CognitiveLevel
	Ceiling    CognitiveLevel
	CanAnswer  bool
}
