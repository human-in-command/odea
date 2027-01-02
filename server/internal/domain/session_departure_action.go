package domain

type SessionDepartureAction string

const (
	SessionDepartureSkip             SessionDepartureAction = "skip"
	SessionDepartureSilentSuperseded SessionDepartureAction = "silent_superseded"
	SessionDepartureAnnounce         SessionDepartureAction = "announce"
)
