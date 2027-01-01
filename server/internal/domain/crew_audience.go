package domain

type CrewAudience struct {
	OwnerUserID int64
	HoldsSeat   bool

	IsForOutside bool
}

func (audience CrewAudience) Includes(actor Actor) bool {
	if actor.UserID <= 0 || actor.UserID != audience.OwnerUserID {
		return false
	}
	return actor.Kind == ActorOperator || (actor.Kind == ActorSession && audience.HoldsSeat)
}
