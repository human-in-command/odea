package domain

type GuestThreadEvent string

const (
	GuestThreadEventJoined   GuestThreadEvent = "joined"
	GuestThreadEventLeft     GuestThreadEvent = "left"
	GuestThreadEventClosed   GuestThreadEvent = "closed"
	GuestThreadEventReopened GuestThreadEvent = "reopened"
)

func AllGuestThreadEvents() []GuestThreadEvent {
	return []GuestThreadEvent{
		GuestThreadEventJoined,
		GuestThreadEventLeft,
		GuestThreadEventClosed,
		GuestThreadEventReopened,
	}
}

func (e GuestThreadEvent) Valid() bool { return inList(e, AllGuestThreadEvents()) }
