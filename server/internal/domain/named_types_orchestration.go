package domain

import "odea/shared/apiv3"

type ActionState = apiv3.ActionState

type HandoffState = apiv3.HandoffState

func AllHandoffStates() []HandoffState { return apiv3.AllHandoffStates() }

type HandoffTrigger = apiv3.HandoffTrigger

func AllHandoffTriggers() []HandoffTrigger { return apiv3.AllHandoffTriggers() }

type HandoffReturnState = apiv3.HandoffReturnState

func AllHandoffReturnStates() []HandoffReturnState { return apiv3.AllHandoffReturnStates() }

type PermissionRequestState = apiv3.PermissionRequestState

const (
	PermissionRequestStateOpen              = apiv3.PermissionRequestStateOpen
	PermissionRequestStateAllowed           = apiv3.PermissionRequestStateAllowed
	PermissionRequestStateDenied            = apiv3.PermissionRequestStateDenied
	PermissionRequestStateExpired           = apiv3.PermissionRequestStateExpired
	PermissionRequestStateAnsweredElsewhere = apiv3.PermissionRequestStateAnsweredElsewhere
	PermissionRequestStateWithdrawn         = apiv3.PermissionRequestStateWithdrawn
	PermissionRequestStateCancelled         = apiv3.PermissionRequestStateCancelled
)

type PulseState = apiv3.PulseState

const (
	PulseStateAliveIdle = apiv3.PulseStateAliveIdle
	PulseStateAliveBusy = apiv3.PulseStateAliveBusy
)

func AllPulseStates() []PulseState { return apiv3.AllPulseStates() }

type CompatStatus = apiv3.CompatStatus

type QuotaReliability = apiv3.QuotaReliability

const QuotaReliabilityAssumed = "assumed"

type ReconnectStep = apiv3.ReconnectStep

const (
	ReconnectStepRequest      = "request"
	ReconnectStepLink         = "link"
	ReconnectStepCode         = "code"
	ReconnectStepVerification = "verification"
	ReconnectStepDone         = "done"
	ReconnectStepFailed       = "failed"
	ReconnectStepExpired      = "expired"
	ReconnectStepCancelled    = "cancelled"
)

func AllReconnectSteps() []ReconnectStep { return apiv3.AllReconnectSteps() }
