package apiv3

import "slices"

type ForYouHistoryKind string

const (
	ForYouHistoryKindDeck                ForYouHistoryKind = "deck"
	ForYouHistoryKindPermission          ForYouHistoryKind = "permission"
	ForYouHistoryKindLaunchConsent       ForYouHistoryKind = "launch_consent"
	ForYouHistoryKindJoinRequest         ForYouHistoryKind = "join_request"
	ForYouHistoryKindEnrollment          ForYouHistoryKind = "enrollment"
	ForYouHistoryKindAgentInvite         ForYouHistoryKind = "agent_invite"
	ForYouHistoryKindGatewayProposal     ForYouHistoryKind = "gateway_proposal"
	ForYouHistoryKindProjectAlert        ForYouHistoryKind = "project_alert"
	ForYouHistoryKindSubscriptionRequest ForYouHistoryKind = "subscription_request"
	ForYouHistoryKindSecretApproval      ForYouHistoryKind = "secret_approval"
	ForYouHistoryKindSessionEnd          ForYouHistoryKind = "session_end"
	ForYouHistoryKindStructureRequest    ForYouHistoryKind = "structure_request"
)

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
		ForYouHistoryKindSubscriptionRequest,
		ForYouHistoryKindSecretApproval,
		ForYouHistoryKindSessionEnd,
		ForYouHistoryKindStructureRequest,
	}
}

func (k ForYouHistoryKind) Valid() bool {
	return slices.Contains(AllForYouHistoryKinds(), k)
}

type ForYouHistoryOutcome string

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
	ForYouHistoryOutcomeClosed            ForYouHistoryOutcome = "closed"
)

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
		ForYouHistoryOutcomeClosed,
	}
}

func (o ForYouHistoryOutcome) Valid() bool {
	return slices.Contains(AllForYouHistoryOutcomes(), o)
}
