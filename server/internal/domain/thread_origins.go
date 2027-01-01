package domain

type ThreadOrigins struct {
	Thread     *StructureOrigin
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
