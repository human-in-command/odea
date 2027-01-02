package domain

type ThreadLinkPerson struct {
	ParticipantID int64
	Handle        string
	Actor         GestureActor
	ReadsFrom     int64
}
