package domain

import "odea/shared/apiv3"

func HandoffSurvivesSessionEnd(reason apiv3.SessionEndReason) bool {
	switch reason {
	case apiv3.SessionEndSessionLeft,
		apiv3.SessionEndFailed,
		apiv3.SessionEndExpired,
		apiv3.SessionEndDetached:
		return true
	default:
		return false
	}
}
