package domain

type SessionOriginReading struct {
	Origin   StructureOrigin
	Audience CrewAudience
}

func (reading SessionOriginReading) ShownTo(actor Actor) *StructureOrigin {
	if !reading.Audience.Includes(actor) {
		return nil
	}
	origin := reading.Origin
	return &origin
}
