package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestForYouHistoryOutcomes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		got  apiv3.ForYouHistoryOutcome
		want apiv3.ForYouHistoryOutcome
	}{
		{"deck answered", DeckHistoryOutcome(true, false, true), apiv3.ForYouHistoryOutcomeAnswered},
		{"deck filed", DeckHistoryOutcome(false, false, true), apiv3.ForYouHistoryOutcomeSeen},
		{"deck closed thread", DeckHistoryOutcome(false, true, false), apiv3.ForYouHistoryOutcomeExpired},
		{"perm allowed", PermissionHistoryOutcome("allowed"), apiv3.ForYouHistoryOutcomeApproved},
		{"perm denied", PermissionHistoryOutcome("denied"), apiv3.ForYouHistoryOutcomeDenied},
		{"perm expired", PermissionHistoryOutcome("expired"), apiv3.ForYouHistoryOutcomeExpired},
		{"perm elsewhere", PermissionHistoryOutcome("answered_elsewhere"), apiv3.ForYouHistoryOutcomeAnsweredElsewhere},
		{"perm cancelled", PermissionHistoryOutcome("cancelled"), apiv3.ForYouHistoryOutcomeWithdrawn},
		{"consent done", LaunchConsentHistoryOutcome("done"), apiv3.ForYouHistoryOutcomeApproved},
		{"consent rejected", LaunchConsentHistoryOutcome("rejected"), apiv3.ForYouHistoryOutcomeDenied},
		{"consent failed", LaunchConsentHistoryOutcome("failed"), apiv3.ForYouHistoryOutcomeFailed},
		{"consent cancelled", LaunchConsentHistoryOutcome("cancelled"), apiv3.ForYouHistoryOutcomeWithdrawn},
		{"join approved", JoinRequestHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"join rejected", JoinRequestHistoryOutcome("rejected"), apiv3.ForYouHistoryOutcomeDenied},
		{"join dismissed", JoinRequestHistoryOutcome("dismissed"), apiv3.ForYouHistoryOutcomeSeen},
		{"join expired", JoinRequestHistoryOutcome("expired"), apiv3.ForYouHistoryOutcomeExpired},
		{"enroll approved", EnrollmentHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"enroll delivered", EnrollmentHistoryOutcome("delivered"), apiv3.ForYouHistoryOutcomeApproved},
		{"enroll rejected", EnrollmentHistoryOutcome("rejected"), apiv3.ForYouHistoryOutcomeDenied},
		{"enroll expired", EnrollmentHistoryOutcome("expired"), apiv3.ForYouHistoryOutcomeExpired},
		{"invite thread", AgentInviteHistoryOutcome("approved_thread"), apiv3.ForYouHistoryOutcomeApproved},
		{"invite team", AgentInviteHistoryOutcome("approved_team"), apiv3.ForYouHistoryOutcomeApproved},
		{"invite refused", AgentInviteHistoryOutcome("refused"), apiv3.ForYouHistoryOutcomeDenied},
		{"invite cancelled", AgentInviteHistoryOutcome("cancelled"), apiv3.ForYouHistoryOutcomeWithdrawn},
		{"gw approved", GatewayProposalHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"gw rejected", GatewayProposalHistoryOutcome("rejected"), apiv3.ForYouHistoryOutcomeDenied},
		{"alert kept", ProjectAlertHistoryOutcome("kept"), apiv3.ForYouHistoryOutcomeKept},
		{"alert restored", ProjectAlertHistoryOutcome("restored"), apiv3.ForYouHistoryOutcomeRestored},
		{"alert superseded", ProjectAlertHistoryOutcome("superseded"), apiv3.ForYouHistoryOutcomeSuperseded},
		{"key on its way", SubscriptionRequestHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"key delivered", SubscriptionRequestHistoryOutcome("done"), apiv3.ForYouHistoryOutcomeApproved},
		{"key refused", SubscriptionRequestHistoryOutcome("refused"), apiv3.ForYouHistoryOutcomeDenied},
		{"key expired", SubscriptionRequestHistoryOutcome("expired"), apiv3.ForYouHistoryOutcomeExpired},
		{"key failed", SubscriptionRequestHistoryOutcome("failed"), apiv3.ForYouHistoryOutcomeFailed},
		{"secret given", SecretApprovalHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"secret refused", SecretApprovalHistoryOutcome("refused"), apiv3.ForYouHistoryOutcomeDenied},
		{"secret expired", SecretApprovalHistoryOutcome("expired"), apiv3.ForYouHistoryOutcomeExpired},
		{"secret withdrawn", SecretApprovalHistoryOutcome("withdrawn"), apiv3.ForYouHistoryOutcomeWithdrawn},
		{"session end approved", SessionEndHistoryOutcome("approved"), apiv3.ForYouHistoryOutcomeApproved},
		{"session end refused", SessionEndHistoryOutcome("refused"), apiv3.ForYouHistoryOutcomeDenied},
		{"structure accepted", StructureRequestHistoryOutcome("applied"), apiv3.ForYouHistoryOutcomeApproved},
		{"structure refused", StructureRequestHistoryOutcome("refused"), apiv3.ForYouHistoryOutcomeDenied},
		{"structure closed", StructureRequestHistoryOutcome("closed"), apiv3.ForYouHistoryOutcomeClosed},
		{"structure outdated", StructureRequestHistoryOutcome("outdated"), apiv3.ForYouHistoryOutcomeSuperseded},
		{"session end withdrawn", SessionEndHistoryOutcome("withdrawn"), apiv3.ForYouHistoryOutcomeWithdrawn},
	} {
		if !tc.got.Valid() {
			t.Errorf("%s: invalid outcome %q", tc.name, tc.got)
		}
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestPermissionHistorySummaryHidesLifecycleSlugs(t *testing.T) {
	t.Parallel()

	for _, slug := range []string{"answered_elsewhere", "withdrawn", "cancelled", "expired", "session_ended"} {
		if got := PermissionHistorySummary(slug); got != "" {
			t.Errorf("PermissionHistorySummary(%q) = %q, want empty", slug, got)
		}
	}
	const reason = "Run the migration tests on the staging database"
	if got := PermissionHistorySummary(reason); got != reason {
		t.Errorf("PermissionHistorySummary(reason) = %q, want it kept as written", got)
	}
	if got := PermissionHistorySummary(""); got != "" {
		t.Errorf("PermissionHistorySummary(\"\") = %q, want empty", got)
	}
}
