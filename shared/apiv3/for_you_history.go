package apiv3

import "slices"

// ForYouHistoryKind identifies a non-question decision category in For You history.
type ForYouHistoryKind string

// Non-question history kinds.
const (
	ForYouHistoryKindDeck            ForYouHistoryKind = "deck"
	ForYouHistoryKindPermission      ForYouHistoryKind = "permission"
	ForYouHistoryKindLaunchConsent   ForYouHistoryKind = "launch_consent"
	ForYouHistoryKindJoinRequest     ForYouHistoryKind = "join_request"
	ForYouHistoryKindEnrollment      ForYouHistoryKind = "enrollment"
	ForYouHistoryKindAgentInvite     ForYouHistoryKind = "agent_invite"
	ForYouHistoryKindGatewayProposal ForYouHistoryKind = "gateway_proposal"
	ForYouHistoryKindProjectAlert    ForYouHistoryKind = "project_alert"
)

// AllForYouHistoryKinds returns every non-question For You history kind.
func AllForYouHistoryKinds() []ForYouHistoryKind {
	return []ForYouHistoryKind{
		ForYouHistoryKindDeck,
		ForYouHistoryKindPermission,
		ForYouHistoryKindLaunchConsent,
		ForYouHistoryKindJoinRequest,
		ForYouHistoryKindEnrollment,
		ForYouHistoryKindAgentInvite,
		ForYouHistoryKindGatewayProposal,
		ForYouHistoryKindProjectAlert,
	}
}

// Valid reports whether k belongs to the closed list of history kinds.
func (k ForYouHistoryKind) Valid() bool {
	return slices.Contains(AllForYouHistoryKinds(), k)
}

// ForYouHistoryOutcome identifies what became of a non-question For You history entry.
type ForYouHistoryOutcome string

// Non-question history outcomes.
const (
	ForYouHistoryOutcomeApproved          ForYouHistoryOutcome = "approved"
	ForYouHistoryOutcomeDenied            ForYouHistoryOutcome = "denied"
	ForYouHistoryOutcomeAnswered          ForYouHistoryOutcome = "answered"
	ForYouHistoryOutcomeSeen              ForYouHistoryOutcome = "seen"
	ForYouHistoryOutcomeExpired           ForYouHistoryOutcome = "expired"
	ForYouHistoryOutcomeWithdrawn         ForYouHistoryOutcome = "withdrawn"
	ForYouHistoryOutcomeAnsweredElsewhere ForYouHistoryOutcome = "answered_elsewhere"
	ForYouHistoryOutcomeFailed            ForYouHistoryOutcome = "failed"
	ForYouHistoryOutcomeKept              ForYouHistoryOutcome = "kept"
	ForYouHistoryOutcomeRestored          ForYouHistoryOutcome = "restored"
	ForYouHistoryOutcomeSuperseded        ForYouHistoryOutcome = "superseded"
)

// AllForYouHistoryOutcomes returns every non-question For You history outcome.
func AllForYouHistoryOutcomes() []ForYouHistoryOutcome {
	return []ForYouHistoryOutcome{
		ForYouHistoryOutcomeApproved,
		ForYouHistoryOutcomeDenied,
		ForYouHistoryOutcomeAnswered,
		ForYouHistoryOutcomeSeen,
		ForYouHistoryOutcomeExpired,
		ForYouHistoryOutcomeWithdrawn,
		ForYouHistoryOutcomeAnsweredElsewhere,
		ForYouHistoryOutcomeFailed,
		ForYouHistoryOutcomeKept,
		ForYouHistoryOutcomeRestored,
		ForYouHistoryOutcomeSuperseded,
	}
}

// Valid reports whether o belongs to the closed list of history outcomes.
func (o ForYouHistoryOutcome) Valid() bool {
	return slices.Contains(AllForYouHistoryOutcomes(), o)
}
