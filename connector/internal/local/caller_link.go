package local

// CallerLink records how Pick tied the command to its session (#1641).
type CallerLink string

const (
	LinkDesignation         CallerLink = "designation"
	LinkProcess             CallerLink = "process"
	LinkToolProcessVariable CallerLink = "tool_process_variable"
	LinkToolVariable        CallerLink = "tool_variable"
)
