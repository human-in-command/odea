package apiv3

type PanelProgress string

const (
	PanelToWrite PanelProgress = "to_write"
	PanelWriting PanelProgress = "writing"
	PanelWritten PanelProgress = "written"
)

func AllPanelProgresses() []PanelProgress {
	return []PanelProgress{PanelToWrite, PanelWriting, PanelWritten}
}

func (p PanelProgress) Valid() bool {
	switch p {
	case PanelToWrite, PanelWriting, PanelWritten:
		return true
	default:
		return false
	}
}
