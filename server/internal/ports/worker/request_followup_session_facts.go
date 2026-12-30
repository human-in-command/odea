package worker

type RequestFollowupSessionFacts struct {
	Target            RequestFollowupTarget
	Ended             bool
	Hibernated        bool
	HumanCardAnswered bool
}
