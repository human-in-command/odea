package domain

type LineageCause string

const (
	LineageCauseNone       LineageCause = "none"
	LineageCauseHandoff    LineageCause = "completed_handoff"
	LineageCauseResumption LineageCause = "resumed_conversation"
)

type LineageContinuation struct {
	Cause                   LineageCause
	AlreadyShared           bool
	PredecessorHandedOver   bool
	PredecessorIsCurrent    bool
	SuccessorHasOtherRelays bool
}

func JoinsPredecessorLineage(next LineageContinuation) bool {
	switch next.Cause {
	case LineageCauseHandoff:
		return next.AlreadyShared || (!next.PredecessorHandedOver && !next.SuccessorHasOtherRelays)
	case LineageCauseResumption:
		return next.PredecessorIsCurrent
	}
	return false
}
