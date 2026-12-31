package domain

type QuestionOpenCounts struct {
	TimedInSession         int
	TimedInThread          int
	BlockingInSession      int
	ExpiredInWindow        int
	FirstTimedInSession    int64
	FirstTimedInThread     int64
	FirstBlockingInSession int64
}
