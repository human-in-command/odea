package domain

type ThreadOrigins struct {
	Thread  *StructureOrigin
	Link    *StructureLink
	Wakeups map[int64]*StructureOrigin
}

func OriginsShownTo(readings []StructureOriginReading, actor Actor) ThreadOrigins {
	shown := ThreadOrigins{Wakeups: map[int64]*StructureOrigin{}}
	for _, reading := range readings {
		switch {
		case !reading.Audience.Includes(actor):
		case reading.WakeupNumber > 0:
			shown.Wakeups[reading.WakeupNumber] = &reading.Origin
		case reading.LinkedAt != nil:
			origin := reading.Origin
			shown.Link = &StructureLink{
				CrewID: origin.CrewID, StructureID: origin.StructureID, Version: origin.Version, Key: PlanThreadKey(origin.Key), LinkedAt: *reading.LinkedAt,
			}
		default:
			shown.Thread = &reading.Origin
		}
	}
	return shown
}
