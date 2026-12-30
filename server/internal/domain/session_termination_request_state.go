package domain

import "odea/shared/apiv3"

type SessionTerminationRequestState = apiv3.SessionTerminationRequestState

const (
	SessionTerminationRequestPending   = apiv3.SessionTerminationRequestPending
	SessionTerminationRequestApproved  = apiv3.SessionTerminationRequestApproved
	SessionTerminationRequestRefused   = apiv3.SessionTerminationRequestRefused
	SessionTerminationRequestWithdrawn = apiv3.SessionTerminationRequestWithdrawn
)
