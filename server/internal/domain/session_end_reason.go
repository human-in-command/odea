package domain

import "odea/shared/apiv3"

// Aliased here so that ports, which may only import domain and the standard library, can use the closed list directly.
type SessionEndReason = apiv3.SessionEndReason

// When an open odea/session.terminate action exists, its requested end reason wins, so an operator-initiated stop never reads as a self-departure.
func ResolveObservedEnd(openStop *apiv3.SessionEndReason) apiv3.SessionEndReason {
	if openStop != nil && openStop.Valid() {
		return *openStop
	}
	return apiv3.SessionEndSessionLeft
}

func ResumableClosedEndReasons() []apiv3.SessionEndReason {
	return []apiv3.SessionEndReason{
		apiv3.SessionEndStopRequested,
		apiv3.SessionEndHandoff,
		apiv3.SessionEndHibernated,
		apiv3.SessionEndSessionLeft,
		apiv3.SessionEndFailed,
		apiv3.SessionEndExpired,
		apiv3.SessionEndTokenRevoked,
		apiv3.SessionEndDetached,
	}
}
