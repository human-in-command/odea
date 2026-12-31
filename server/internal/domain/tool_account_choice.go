package domain

type ToolAccountChoiceWrite struct {
	Kind    string
	Enabled bool
}

const (
	ChoiceSuspended  = "suspended"
	ChoiceManualOnly = "manual_only"
	ChoiceAutoPick   = "auto_pick"
)
