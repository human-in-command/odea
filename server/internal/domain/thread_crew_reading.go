package domain

type ThreadCrewReading struct {
	Crew     ThreadCrew
	Audience CrewAudience
}

func (reading *ThreadCrewReading) ShownTo(actor Actor) *ThreadCrew {
	if reading == nil || !reading.Audience.Includes(actor) {
		return nil
	}
	return &reading.Crew
}
