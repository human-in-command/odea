package domain

type MovedRequest struct {
	Request  RequestFollowupRequest
	From     Seat
	Holders  int
	IsEnded  bool
	Receiver RequestReceiver
	Holder   string
}
