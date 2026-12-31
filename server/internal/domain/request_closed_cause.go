package domain

import "odea/shared/apiv3"

type RequestClosedCause = apiv3.RequestClosedCause

const (
	RequestClosedCauseLeftThread   = apiv3.RequestClosedCauseLeftThread
	RequestClosedCauseSessionEnded = apiv3.RequestClosedCauseSessionEnded
	RequestClosedCauseExpired      = apiv3.RequestClosedCauseExpired
)

func AllRequestClosedCauses() []RequestClosedCause { return apiv3.AllRequestClosedCauses() }
