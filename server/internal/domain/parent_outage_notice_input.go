package domain

type ParentOutageNoticeInput struct {
	HasParentSession    bool
	ChildEnded          bool
	Cause               UnavailableCause
	BlockingOpenRequest bool
	EpisodeKey          string
	NotifiedEpisodeKey  string
}
