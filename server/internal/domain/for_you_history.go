package domain

import "odea/shared/apiv3"

type (
	ForYouHistoryKind    = apiv3.ForYouHistoryKind
	ForYouHistoryOutcome = apiv3.ForYouHistoryOutcome
)

func DeckHistoryOutcome(answered bool, threadClosed bool, filed bool) apiv3.ForYouHistoryOutcome {
	if answered {
		return apiv3.ForYouHistoryOutcomeAnswered
	}
	if threadClosed && !filed {
		return apiv3.ForYouHistoryOutcomeExpired
	}
	return apiv3.ForYouHistoryOutcomeSeen
}

func PermissionHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch apiv3.PermissionRequestState(state) {
	case apiv3.PermissionRequestStateAllowed:
		return apiv3.ForYouHistoryOutcomeApproved
	case apiv3.PermissionRequestStateDenied:
		return apiv3.ForYouHistoryOutcomeDenied
	case apiv3.PermissionRequestStateExpired:
		return apiv3.ForYouHistoryOutcomeExpired
	case apiv3.PermissionRequestStateAnsweredElsewhere:
		return apiv3.ForYouHistoryOutcomeAnsweredElsewhere
	default:
		return apiv3.ForYouHistoryOutcomeWithdrawn
	}
}

func LaunchConsentHistoryOutcome(actionState string) apiv3.ForYouHistoryOutcome {
	switch apiv3.ActionState(actionState) {
	case apiv3.ActionStateDone:
		return apiv3.ForYouHistoryOutcomeApproved
	case apiv3.ActionStateRejected:
		return apiv3.ForYouHistoryOutcomeDenied
	case apiv3.ActionStateFailed:
		return apiv3.ForYouHistoryOutcomeFailed
	default:
		return apiv3.ForYouHistoryOutcomeWithdrawn
	}
}

func JoinRequestHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch state {
	case "approved":
		return apiv3.ForYouHistoryOutcomeApproved
	case "rejected":
		return apiv3.ForYouHistoryOutcomeDenied
	case "dismissed":
		return apiv3.ForYouHistoryOutcomeSeen
	default:
		return apiv3.ForYouHistoryOutcomeExpired
	}
}

func EnrollmentHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch state {
	case "approved", "delivered":
		return apiv3.ForYouHistoryOutcomeApproved
	case "rejected":
		return apiv3.ForYouHistoryOutcomeDenied
	default:
		return apiv3.ForYouHistoryOutcomeExpired
	}
}

func AgentInviteHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch state {
	case "approved_thread", "approved_team":
		return apiv3.ForYouHistoryOutcomeApproved
	case "refused":
		return apiv3.ForYouHistoryOutcomeDenied
	default:
		return apiv3.ForYouHistoryOutcomeWithdrawn
	}
}

func GatewayProposalHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	if state == "approved" {
		return apiv3.ForYouHistoryOutcomeApproved
	}
	return apiv3.ForYouHistoryOutcomeDenied
}

func ProjectAlertHistoryOutcome(resolution string) apiv3.ForYouHistoryOutcome {
	switch resolution {
	case "restored":
		return apiv3.ForYouHistoryOutcomeRestored
	case "superseded":
		return apiv3.ForYouHistoryOutcomeSuperseded
	default:
		return apiv3.ForYouHistoryOutcomeKept
	}
}

func SubscriptionRequestHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch apiv3.CredentialEntrustmentState(state) {
	case apiv3.CredentialEntrustmentRefused:
		return apiv3.ForYouHistoryOutcomeDenied
	case apiv3.CredentialEntrustmentExpired:
		return apiv3.ForYouHistoryOutcomeExpired
	case apiv3.CredentialEntrustmentFailed:
		return apiv3.ForYouHistoryOutcomeFailed
	default:
		return apiv3.ForYouHistoryOutcomeApproved
	}
}

func SecretApprovalHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch SecretShareApprovalState(state) {
	case SecretShareApprovalApproved:
		return apiv3.ForYouHistoryOutcomeApproved
	case SecretShareApprovalRefused:
		return apiv3.ForYouHistoryOutcomeDenied
	case SecretShareApprovalExpired:
		return apiv3.ForYouHistoryOutcomeExpired
	default:
		return apiv3.ForYouHistoryOutcomeWithdrawn
	}
}

func SessionEndHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch apiv3.SessionTerminationRequestState(state) {
	case apiv3.SessionTerminationRequestApproved:
		return apiv3.ForYouHistoryOutcomeApproved
	case apiv3.SessionTerminationRequestRefused:
		return apiv3.ForYouHistoryOutcomeDenied
	default:
		return apiv3.ForYouHistoryOutcomeWithdrawn
	}
}

func StructureRequestHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	switch StructureChangeState(state) {
	case StructureChangeApplied:
		return apiv3.ForYouHistoryOutcomeApproved
	case StructureChangeRefused:
		return apiv3.ForYouHistoryOutcomeDenied
	case StructureChangeClosed:
		return apiv3.ForYouHistoryOutcomeClosed
	default:
		return apiv3.ForYouHistoryOutcomeSuperseded
	}
}

const PermissionReasonSessionEnded = "session_ended"

func PermissionHistorySummary(reason string) string {
	switch reason {
	case string(apiv3.PermissionRequestStateAnsweredElsewhere),
		string(apiv3.PermissionRequestStateWithdrawn),
		string(apiv3.PermissionRequestStateCancelled),
		string(apiv3.PermissionRequestStateExpired),
		PermissionReasonSessionEnded:
		return ""
	default:
		return reason
	}
}
