package domain

type MovedRequest struct {
	Request       RequestFollowupRequest
	From          Seat
	Holders       int
	Cause         RequestMoveCause
	Receiver      RequestReceiver
	Holder        string
	IsHanded      bool
	IsFromOutside bool
}
