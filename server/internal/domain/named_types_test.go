package domain

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestNamedTypesValid(t *testing.T) {
	t.Parallel()
	if !ThreadState("open").Valid() || ThreadState("opened").Valid() {
		t.Fatal("ThreadState.Valid")
	}
	if !SessionState("will_not_answer").Valid() || SessionState("silent").Valid() {
		t.Fatal("SessionState.Valid")
	}
	if !HandoffTrigger("hibernate").Valid() || HandoffTrigger("x").Valid() {
		t.Fatal("HandoffTrigger.Valid")
	}
	if !RemarkAnchorState("found").Valid() || RemarkAnchorState("").Valid() {
		t.Fatal("RemarkAnchorState.Valid")
	}
	if !BlockVersionOperation("restore").Valid() || BlockVersionOperation("delete").Valid() {
		t.Fatal("BlockVersionOperation.Valid")
	}
	if !HumanSecretState("available").Valid() || HumanSecretState("deleted").Valid() {
		t.Fatal("HumanSecretState.Valid")
	}
	if !GatewayPermission("read_ask").Valid() || GatewayPermission("admin").Valid() {
		t.Fatal("GatewayPermission.Valid")
	}
	if !GatewayHistoryScope("since_creation").Valid() || GatewayHistoryScope("since_entry").Valid() {
		t.Fatal("GatewayHistoryScope.Valid")
	}
	if !GatewayProposalAction("rearm").Valid() || GatewayProposalAction("delete").Valid() {
		t.Fatal("GatewayProposalAction.Valid")
	}
	if !GatewayProposalWireState("pending_approval").Valid() || GatewayProposalWireState("pending").Valid() {
		t.Fatal("GatewayProposalWireState.Valid")
	}
	if !MessageKind("request").Valid() || MessageKind("event").Valid() {
		t.Fatal("MessageKind.Valid")
	}
	if !AgentNature("tool").Valid() || AgentNature("bot").Valid() {
		t.Fatal("AgentNature.Valid")
	}
	if !GatewayState("to_activate").Valid() || GatewayState("pending").Valid() {
		t.Fatal("GatewayState.Valid")
	}
	if !ForYouItemState("filed").Valid() || ForYouItemState("closed").Valid() {
		t.Fatal("ForYouItemState.Valid")
	}
	if !TeamRequestState("accepted").Valid() || TeamRequestState("pending").Valid() {
		t.Fatal("TeamRequestState.Valid")
	}
	if !AnnouncementState("stopped").Valid() || AnnouncementState("paused").Valid() {
		t.Fatal("AnnouncementState.Valid")
	}
	if !WelcomeRequestState("in_progress").Valid() || WelcomeRequestState("failed").Valid() {
		t.Fatal("WelcomeRequestState.Valid")
	}
	if !HandoffReturnState("returned").Valid() || HandoffReturnState("back").Valid() {
		t.Fatal("HandoffReturnState.Valid")
	}
	if !PermissionRequestState("answered_elsewhere").Valid() || !PermissionRequestState("cancelled").Valid() || PermissionRequestState("closed").Valid() {
		t.Fatal("PermissionRequestState.Valid")
	}
	if !PulseState("alive_busy").Valid() || PulseState("idle").Valid() {
		t.Fatal("PulseState.Valid")
	}
	if !EnrollRepoState("linked").Valid() || !EnrollRepoState("retired").Valid() || EnrollRepoState("missing").Valid() {
		t.Fatal("EnrollRepoState.Valid")
	}
	if !ToolAccountState("excluded").Valid() || ToolAccountState("active").Valid() {
		t.Fatal("ToolAccountState.Valid")
	}
	if !ToolAccountMode("manual_only").Valid() || ToolAccountMode("disabled").Valid() {
		t.Fatal("ToolAccountMode.Valid")
	}
	if !CapabilityAnswerState("yes").Valid() || CapabilityAnswerState("maybe").Valid() {
		t.Fatal("CapabilityAnswerState.Valid")
	}
	if !ConnectorHealthState("degraded").Valid() || ConnectorHealthState("offline").Valid() {
		t.Fatal("ConnectorHealthState.Valid")
	}
	if !EnrollmentState("delivered").Valid() || EnrollmentState("done").Valid() {
		t.Fatal("EnrollmentState.Valid")
	}
	if !StarterState("ready").Valid() || StarterState("busy").Valid() {
		t.Fatal("StarterState.Valid")
	}
	if !DeckAccessMode("edit").Valid() || DeckAccessMode("write").Valid() {
		t.Fatal("DeckAccessMode.Valid")
	}
	if !DeckNature("decide").Valid() || DeckNature("draft").Valid() {
		t.Fatal("DeckNature.Valid")
	}
	if !DeckAudience("agents").Valid() || DeckAudience("all").Valid() {
		t.Fatal("DeckAudience.Valid")
	}
	if !DeckInboxComment("automatic").Valid() || DeckInboxComment("other").Valid() {
		t.Fatal("DeckInboxComment.Valid")
	}
	if !ProposalOperation("archive").Valid() || ProposalOperation("add").Valid() {
		t.Fatal("ProposalOperation.Valid")
	}
	if !ProposalState("withdrawn").Valid() || ProposalState("pending").Valid() {
		t.Fatal("ProposalState.Valid")
	}
	if !CompatStatus("supported").Valid() || CompatStatus("broken").Valid() {
		t.Fatal("CompatStatus.Valid")
	}
	if !QuotaReliability("assumed").Valid() || QuotaReliability("guessed").Valid() {
		t.Fatal("QuotaReliability.Valid")
	}
	if !ReconnectStep("link").Valid() || ReconnectStep("pending").Valid() {
		t.Fatal("ReconnectStep.Valid")
	}
	if !BreadcrumbKind("life_sign").Valid() || BreadcrumbKind("unknown").Valid() {
		t.Fatal("BreadcrumbKind.Valid")
	}
	if !DecisionKind("mandate").Valid() || DecisionKind("unknown").Valid() {
		t.Fatal("DecisionKind.Valid")
	}
	if !MessageDisplay("inline").Valid() || MessageDisplay("tiny").Valid() {
		t.Fatal("MessageDisplay.Valid")
	}
	if !ThreadClosedReason("voluntary").Valid() || ThreadClosedReason("unknown").Valid() {
		t.Fatal("ThreadClosedReason.Valid")
	}
	if !ThreadTier("fresh").Valid() || ThreadTier("hot").Valid() {
		t.Fatal("ThreadTier.Valid")
	}
	if !ThreadType("closed").Valid() || ThreadType("open").Valid() {
		t.Fatal("ThreadType.Valid")
	}
	if !ThreadEntry("free").Valid() || ThreadEntry("unknown").Valid() {
		t.Fatal("ThreadEntry.Valid")
	}
	if !ThreadMandateMode("fixed").Valid() || ThreadMandateMode("unknown").Valid() {
		t.Fatal("ThreadMandateMode.Valid")
	}
	if !BlockType("section").Valid() || BlockType("image").Valid() {
		t.Fatal("BlockType.Valid")
	}
	if !DeckNature("decide").Valid() || DeckNature("write").Valid() {
		t.Fatal("DeckNature.Valid")
	}
	if !DocumentAudience("human").Valid() || DocumentAudience("all").Valid() {
		t.Fatal("DocumentAudience.Valid")
	}
	if !DeckFeedbackAction("send").Valid() || DeckFeedbackAction("reject").Valid() {
		t.Fatal("DeckFeedbackAction.Valid")
	}
	if !DeckFeedbackComment("unopened").Valid() || DeckFeedbackComment("unknown").Valid() {
		t.Fatal("DeckFeedbackComment.Valid")
	}
	if !DeckFeedbackState("filed").Valid() || DeckFeedbackState("closed").Valid() {
		t.Fatal("DeckFeedbackState.Valid")
	}
	if !ChoiceKind("repository").Valid() || !ChoiceKind("repository_zdr").Valid() || ChoiceKind("unknown").Valid() {
		t.Fatal("ChoiceKind.Valid")
	}
	if !ChoiceState("confirmed").Valid() || ChoiceState("pending").Valid() {
		t.Fatal("ChoiceState.Valid")
	}
	if !ConnectorAckCode("foreign_machine").Valid() || !ConnectorAckCode("session_ended").Valid() || ConnectorAckCode("ok").Valid() {
		t.Fatal("ConnectorAckCode.Valid")
	}
	if !DeliveryAckCode("future_cursor").Valid() || DeliveryAckCode("ok").Valid() {
		t.Fatal("DeliveryAckCode.Valid")
	}
	if !WaitRejectedCode("not_claimed").Valid() || WaitRejectedCode("ended").Valid() || WaitRejectedCode("ok").Valid() {
		t.Fatal("WaitRejectedCode.Valid")
	}
	if !UsageWindowName("15m").Valid() || UsageWindowName("30m").Valid() {
		t.Fatal("UsageWindowName.Valid")
	}
	if !WelcomeAccess("api").Valid() || WelcomeAccess("web").Valid() {
		t.Fatal("WelcomeAccess.Valid")
	}
	if !WakeupSource("connector").Valid() || WakeupSource("manual").Valid() {
		t.Fatal("WakeupSource.Valid")
	}
	if !QuotaUnit("percent").Valid() || QuotaUnit("bytes").Valid() {
		t.Fatal("QuotaUnit.Valid")
	}
	if !CapabilitiesSource("connector").Valid() || CapabilitiesSource("manual").Valid() {
		t.Fatal("CapabilitiesSource.Valid")
	}
	if !GuestMessageAuthorKind("guest").Valid() || GuestMessageAuthorKind("bot").Valid() {
		t.Fatal("GuestMessageAuthorKind.Valid")
	}
	if !GatewayAllowedAction("deposit a document").Valid() || GatewayAllowedAction("delete").Valid() {
		t.Fatal("GatewayAllowedAction.Valid")
	}
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"AttachmentPreviewState", AttachmentPreviewState("ready").Valid() && !AttachmentPreviewState("done").Valid()},
		{"AttachmentPreviewKind", AttachmentPreviewKind("image").Valid() && !AttachmentPreviewKind("audio").Valid()},
		{"DeckState", DeckState("draft").Valid() && !DeckState("archived").Valid()},
		{"HumanReadState", HumanReadState("new").Valid() && !HumanReadState("modified").Valid()},
		{"ProjectStatus", ProjectStatus("active").Valid() && !ProjectStatus("closed").Valid()},
		{"DriftKind", DriftKind("timer").Valid() && !DriftKind("disk").Valid()},
		{"RepositoryAlertKind", RepositoryAlertKind("conflicting_edits").Valid() && !RepositoryAlertKind("other").Valid()},
		{"PreflightIssueKind", PreflightIssueKind("path").Valid() && !PreflightIssueKind("email").Valid()},
		{"MachineKind", MachineKind("machine").Valid() && !MachineKind("phone").Valid()},
		{"SheetAuthorKind", SheetAuthorKind("human").Valid() && !SheetAuthorKind("system").Valid()},
		{"ThreadSheetState", ThreadSheetState("pending").Valid() && !ThreadSheetState("open").Valid()},
		{"ThreadMarkKind", ThreadMarkKind("pin").Valid() && !ThreadMarkKind("star").Valid()},
		{"AuthFactorKind", AuthFactorKind("passkey").Valid() && !AuthFactorKind("totp").Valid()},
		{"AuthFactorAction", AuthFactorAction("changed").Valid() && !AuthFactorAction("retrait").Valid()},
		{"InviteStatus", InviteStatus("waiting_for_session").Valid() && !InviteStatus("sent").Valid()},
		{"AnnouncementWireState", AnnouncementWireState("open").Valid() && !AnnouncementWireState("active").Valid()},
		{"GatewayPresenceState", GatewayPresenceState("silent").Valid() && !GatewayPresenceState("away").Valid()},
		{"AvailabilityActivityState", AvailabilityActivityState("revoked").Valid() && !AvailabilityActivityState("closed").Valid()},
		{"AccountKind", AccountKind("person").Valid() && !AccountKind("admin").Valid()},
		{"AccountArea", AccountArea("work").Valid() && !AccountArea("threads").Valid()},
		{"OrgAccountState", OrgAccountState("suspended").Valid() && !OrgAccountState("disabled").Valid()},
		{"WelcomeRepoQuestionKind", WelcomeRepoQuestionKind("stale").Valid() && !WelcomeRepoQuestionKind("missing").Valid()},
	} {
		if !tc.ok {
			t.Fatalf("%s.Valid", tc.name)
		}
	}
	// AgentTypeNature classifies every agent_type into its closed nature and
	// preserves legacy IsHumanAgentType, IsGuestAgentType, and PublicAgentToolLabel.
	natureCases := []struct {
		raw       string
		want      AgentNature
		wantHuman bool
		wantGuest bool
		wantLabel string
	}{
		{"guest", AgentNatureGuest, false, true, ""},
		{"invite", AgentNatureTool, false, false, ToolDisplayName("invite")},
		{"gateway", AgentNatureTool, false, false, ToolDisplayName("gateway")},
		{"app", AgentNatureApplication, false, false, ""},
		{"application", AgentNatureApplication, false, false, ""},
		{"human", AgentNatureHuman, true, false, ""},
		{"humain", AgentNatureTool, false, false, ToolDisplayName("humain")},
		{" HUMAN ", AgentNatureHuman, true, false, ""},
		{"Guest", AgentNatureGuest, false, true, ""},
		{"claude-code", AgentNatureTool, false, false, ToolDisplayName("claude-code")},
		{"gemini", AgentNatureTool, false, false, ToolDisplayName("gemini")},
		{"", AgentNatureTool, false, false, ""},
	}
	for _, tc := range natureCases {
		if got := AgentTypeNature(tc.raw); got != tc.want {
			t.Fatalf("AgentTypeNature(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := IsHumanAgentType(tc.raw); got != tc.wantHuman {
			t.Fatalf("IsHumanAgentType(%q) = %v, want %v", tc.raw, got, tc.wantHuman)
		}
		if got := IsGuestAgentType(tc.raw); got != tc.wantGuest {
			t.Fatalf("IsGuestAgentType(%q) = %v, want %v", tc.raw, got, tc.wantGuest)
		}
		if got := PublicAgentToolLabel(tc.raw); got != tc.wantLabel {
			t.Fatalf("PublicAgentToolLabel(%q) = %q, want %q", tc.raw, got, tc.wantLabel)
		}
	}
	if !IsGatewayAgentType("gateway") || !IsGatewayAgentType("guest") || IsGatewayAgentType("claude-code") {
		t.Fatal("IsGatewayAgentType mismatch")
	}
	for raw, want := range map[string]string{
		"invite": "guest", " Invite ": "guest", "humain": "human", "Humain": "human",
		" claude-code ": "claude-code", "Guest": "Guest", "": "",
	} {
		if got := CanonicalAgentType(raw); got != want {
			t.Fatalf("CanonicalAgentType(%q) = %q, want %q", raw, got, want)
		}
	}
	// A value already stored converts and is kept as is.
	if got := ThreadState("legacy"); string(got) != "legacy" {
		t.Fatalf("conversion changed the value: %q", got)
	}
	if !ParticipantRole("creator").Valid() || ParticipantRole("owner").Valid() {
		t.Fatal("ParticipantRole.Valid")
	}
	if !WakeupState("withdrawn").Valid() || WakeupState("paused").Valid() {
		t.Fatal("WakeupState.Valid")
	}
	if !MessageEvent("question_closed").Valid() || MessageEvent("other").Valid() {
		t.Fatal("MessageEvent.Valid")
	}
	if !CapabilityLevel("tool_account").Valid() || CapabilityLevel("org").Valid() {
		t.Fatal("CapabilityLevel.Valid")
	}
	if !ToolAccountType("subscription").Valid() || ToolAccountType("free").Valid() {
		t.Fatal("ToolAccountType.Valid")
	}
	if !WelcomeBirthKind("successor").Valid() || WelcomeBirthKind("clone").Valid() {
		t.Fatal("WelcomeBirthKind.Valid")
	}
	if !CapabilityStaleKind("guide").Valid() || CapabilityStaleKind("doc").Valid() {
		t.Fatal("CapabilityStaleKind.Valid")
	}
	if !SessionStartOutcome("resumed").Valid() || SessionStartOutcome("failed").Valid() {
		t.Fatal("SessionStartOutcome.Valid")
	}
	if !HealthStatus("degraded").Valid() || HealthStatus("down").Valid() {
		t.Fatal("HealthStatus.Valid")
	}
	if !LaunchModelSource("arbitration").Valid() || LaunchModelSource("default").Valid() {
		t.Fatal("LaunchModelSource.Valid")
	}
	if !PresetPlace("for_you").Valid() || PresetPlace("inbox").Valid() {
		t.Fatal("PresetPlace.Valid")
	}
	if !AvailabilityDirection("listen").Valid() || AvailabilityDirection("send").Valid() {
		t.Fatal("AvailabilityDirection.Valid")
	}
	if !LaunchBlockerReason("connected_no_agent").Valid() || LaunchBlockerReason("offline").Valid() {
		t.Fatal("LaunchBlockerReason.Valid")
	}
	if !AvailabilityActivityRole("announcer").Valid() || AvailabilityActivityRole("viewer").Valid() {
		t.Fatal("AvailabilityActivityRole.Valid")
	}
	if !SessionAnswerReason("subscription_paused").Valid() || SessionAnswerReason("busy").Valid() {
		t.Fatal("SessionAnswerReason.Valid")
	}
	if !QuotaForecastVerdict("likely_holds").Valid() || QuotaForecastVerdict("maybe").Valid() {
		t.Fatal("QuotaForecastVerdict.Valid")
	}
	if !CapabilityScope("session").Valid() || !CapabilityScope("account").Valid() || CapabilityScope("org").Valid() {
		t.Fatal("CapabilityScope.Valid")
	}
	if !ActivityState("working").Valid() || ActivityState("busy").Valid() {
		t.Fatal("ActivityState.Valid")
	}
	if !CapabilityEntryKind("yes").Valid() || CapabilityEntryKind("no").Valid() {
		t.Fatal("CapabilityEntryKind.Valid")
	}
	if !EffortLevel("xhigh").Valid() || EffortLevel("huge").Valid() {
		t.Fatal("EffortLevel.Valid")
	}
	if !HumanPresenceState("online").Valid() || HumanPresenceState("available").Valid() {
		t.Fatal("HumanPresenceState.Valid")
	}
	if !GatewayPresenceState("seen").Valid() || GatewayPresenceState("online").Valid() {
		t.Fatal("GatewayPresenceState.Valid")
	}
	if !MachineKind("application").Valid() || MachineKind("phone").Valid() {
		t.Fatal("MachineKind.Valid")
	}
	if !CognitiveLevel("expert").Valid() || CognitiveLevel("high").Valid() {
		t.Fatal("CognitiveLevel.Valid")
	}
	if !SessionEndMode("odea_only").Valid() || SessionEndMode("agora_seul").Valid() {
		t.Fatal("SessionEndMode.Valid")
	}
	if !SessionEndReasonCode("session_asleep").Valid() || SessionEndReasonCode("offline").Valid() {
		t.Fatal("SessionEndReasonCode.Valid")
	}
	if !InstallationAccountStatus("ready").Valid() || InstallationAccountStatus("up").Valid() {
		t.Fatal("InstallationAccountStatus.Valid")
	}
	if !DeliveryItemKind("breadcrumb").Valid() || DeliveryItemKind("event").Valid() {
		t.Fatal("DeliveryItemKind.Valid")
	}
	if !EffectiveWakeMode("on_message").Valid() || EffectiveWakeMode("webhook").Valid() {
		t.Fatal("EffectiveWakeMode.Valid")
	}
	if !BillingTier("free").Valid() || BillingTier("pro").Valid() {
		t.Fatal("BillingTier.Valid")
	}
	if !GuideStepState("current").Valid() || GuideStepState("next").Valid() {
		t.Fatal("GuideStepState.Valid")
	}
	if !GuideAgentState("ready").Valid() || GuideAgentState("installed").Valid() {
		t.Fatal("GuideAgentState.Valid")
	}
	if !DeckState("reviewed").Valid() || DeckState("unknown").Valid() {
		t.Fatal("DeckState.Valid")
	}
	if !SheetAuthorKind("import").Valid() || SheetAuthorKind("unknown").Valid() {
		t.Fatal("SheetAuthorKind.Valid")
	}
	if !AuthFactorKind("code").Valid() || !AuthFactorKind("passkey").Valid() || AuthFactorKind("sms").Valid() {
		t.Fatal("AuthFactorKind.Valid")
	}
	for _, ev := range []MessageEvent{"closed_no_agent", "gateway_proposal", "gateway_proposal_decided", "invite_approved", "invite_pending", "invite_refused", "question_reminder", "secret_for_human", "effort", "step_added"} {
		if !ev.Valid() {
			t.Fatalf("MessageEvent(%q).Valid = false", ev)
		}
	}
	if !AgentFeedbackStatus("triaged").Valid() || AgentFeedbackStatus("closed").Valid() {
		t.Fatal("AgentFeedbackStatus.Valid")
	}
	if !ArbitrationKind("handoff").Valid() || ArbitrationKind("other").Valid() {
		t.Fatal("ArbitrationKind.Valid")
	}
	if !NetworkLinkKind("runs").Valid() || NetworkLinkKind("owns").Valid() {
		t.Fatal("NetworkLinkKind.Valid")
	}
	if !IncidentKind("config_drift").Valid() || IncidentKind("unknown").Valid() {
		t.Fatal("IncidentKind.Valid")
	}
}

func TestCapabilityScopeMatchesCapabilitiesYAML(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../shared/capabilities.yaml")
	if err != nil {
		t.Fatalf("read capabilities.yaml: %v", err)
	}
	porteeToScope := map[string]CapabilityScope{
		"session":      CapabilityScopeSession,
		"installation": CapabilityScopeInstallation,
		"machine":      CapabilityScopeMachine,
		"compte":       CapabilityScopeAccount,
	}
	seen := make(map[CapabilityScope]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "portee:") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(trimmed, "portee:"))
		scope, ok := porteeToScope[val]
		if !ok {
			t.Fatalf("unknown portee %q in capabilities.yaml", val)
		}
		if !scope.Valid() {
			t.Fatalf("CapabilityScope(%q).Valid() = false", scope)
		}
		seen[scope] = true
	}
	for _, scope := range AllCapabilityScopes() {
		if !seen[scope] {
			t.Fatalf("AllCapabilityScopes contains %q which is unused in capabilities.yaml", scope)
		}
	}
}

func TestAllReconnectStepsMatchesMigrationCheck(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../db/migrations/000003_connector_runtime.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	_, after, ok := strings.Cut(string(raw), "CHECK (step IN (")
	if !ok {
		t.Fatal("CHECK (step IN (...) not found in 000003_connector_runtime.sql")
	}
	inside, _, ok := strings.Cut(after, "))")
	if !ok {
		t.Fatal("unterminated CHECK (step IN (...)) in 000003_connector_runtime.sql")
	}
	var want []string
	for _, part := range strings.Split(inside, ",") {
		v := strings.Trim(strings.TrimSpace(part), "'")
		if v != "" {
			want = append(want, v)
		}
	}
	got := make([]string, len(AllReconnectSteps()))
	for i, s := range AllReconnectSteps() {
		got[i] = string(s)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("AllReconnectSteps() = %v, migration CHECK = %v", got, want)
	}
}
