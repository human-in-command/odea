package domain

import "errors"

type HandoffWaitCause string

const (
	HandoffWaitNoModel      HandoffWaitCause = "no_model"
	HandoffWaitLevelsUnread HandoffWaitCause = "levels_unread"
)

func AllHandoffWaitCauses() []HandoffWaitCause {
	return []HandoffWaitCause{HandoffWaitNoModel, HandoffWaitLevelsUnread}
}

func (c HandoffWaitCause) Valid() bool { return inList(c, AllHandoffWaitCauses()) }

func HandoffWaitCauseOf(err error) HandoffWaitCause {
	if errors.Is(err, ErrLevelsUnread) {
		return HandoffWaitLevelsUnread
	}
	if errors.Is(err, ErrOutsideLevels) {
		return HandoffWaitNoModel
	}
	return ""
}
