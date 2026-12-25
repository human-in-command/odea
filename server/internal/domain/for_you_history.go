package domain

import "odea/shared/apiv3"

// ForYouHistoryKind and ForYouHistoryOutcome alias the closed-list history types.
type (
	ForYouHistoryKind    = apiv3.ForYouHistoryKind
	ForYouHistoryOutcome = apiv3.ForYouHistoryOutcome
)

// DeckHistoryOutcome maps a settled deck's answer state and thread closure to
// its For You history outcome.
func DeckHistoryOutcome(answered bool, threadClosed bool, filed bool) apiv3.ForYouHistoryOutcome {
	if answered {
		return apiv3.ForYouHistoryOutcomeAnswered
	}
	if threadClosed && !filed {
		return apiv3.ForYouHistoryOutcomeExpired
	}
	return apiv3.ForYouHistoryOutcomeSeen
}

// PermissionHistoryOutcome maps a settled permission_requests state to its
// For You history outcome.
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

// LaunchConsentHistoryOutcome maps a finished launch consent action state to
// its For You history outcome.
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

// JoinRequestHistoryOutcome maps a resolved entry_requests state to its For You
// history outcome.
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

// EnrollmentHistoryOutcome maps a resolved enrollments state to its For You
// history outcome.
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

// AgentInviteHistoryOutcome maps a resolved pending_agent_invites state to its
// For You history outcome.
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

// GatewayProposalHistoryOutcome maps a resolved gateway_proposals state to its
// For You history outcome.
func GatewayProposalHistoryOutcome(state string) apiv3.ForYouHistoryOutcome {
	if state == "approved" {
		return apiv3.ForYouHistoryOutcomeApproved
	}
	return apiv3.ForYouHistoryOutcomeDenied
}

// ProjectAlertHistoryOutcome maps a resolved repository_alerts resolution to
// its For You history outcome.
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
