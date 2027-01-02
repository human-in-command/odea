package domain

type FollowedCrew struct {
	ID        int64
	Owner     int64
	IsRemoved bool
}

func (crew FollowedCrew) RemovedWork() CrewWork {
	return CrewWork{CrewID: crew.ID, IsRemoved: true, Situation: CrewSituation{Owner: crew.Owner}}
}
