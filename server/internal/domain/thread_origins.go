package domain

type ThreadOrigins struct {
	Thread     *StructureOrigin
	Link       *StructureLink
	Wakeups    map[int64]*StructureOrigin
	Agreements map[int64][]OriginAgreement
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

func (origins *ThreadOrigins) ShowAgreements(agreements []OriginAgreement, actor Actor) {
	origins.Agreements = map[int64][]OriginAgreement{}
	for _, agreement := range agreements {
		if agreement.Audience.Includes(actor) {
			origins.Agreements[agreement.WakeupNumber] = append(origins.Agreements[agreement.WakeupNumber], agreement)
		}
	}
}
