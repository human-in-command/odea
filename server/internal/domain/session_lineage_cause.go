package domain

type LineageCause string

const (
	LineageCauseNone       LineageCause = "none"
	LineageCauseHandoff    LineageCause = "completed_handoff"
	LineageCauseResumption LineageCause = "resumed_conversation"
)
