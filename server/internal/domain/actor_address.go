package domain

func (a Actor) Address() string {
	if a.Kind == ActorSession && a.SessionCode != "" {
		return a.Handle() + "#" + a.SessionCode
	}
	return a.Handle()
}
