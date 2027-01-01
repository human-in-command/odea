package domain

type ThreadOrigins struct {
	Thread  *StructureOrigin
	Wakeups map[int64]*StructureOrigin
}

func OriginsShownTo(readings []StructureOriginReading, actor Actor) ThreadOrigins {
	shown := ThreadOrigins{Wakeups: map[int64]*StructureOrigin{}}
	for _, reading := range readings {
		switch {
		case !reading.Audience.Includes(actor):
		case reading.WakeupNumber > 0:
			shown.Wakeups[reading.WakeupNumber] = &reading.Origin
		default:
			shown.Thread = &reading.Origin
		}
	}
	return shown
}
