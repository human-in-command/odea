package domain

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

// liveEventSamples gives each line of testdata/live_events.golden its payload.
// The file was written from the free maps published before the payloads were
// typed: a line that no longer matches is a change of the wire.
func liveEventSamples() map[string]LiveEvent {
	i64 := func(v int64) *int64 { return &v }
	high, name, at := "high", "d", "2026-01-02T03:04:05Z"
	return map[string]LiveEvent{
		"message_created/plain":                          LiveMessageCreated{ThreadID: 1, MessageID: 2, Kind: "system"},
		"message_created/warm_hibernate_without_message": LiveMessageCreated{ThreadID: 1, Kind: "system"},
		"message_created/handoff_invited":                LiveMessageCreated{ThreadID: 1, MessageID: 2, HandoffID: 3, Event: "invited"},
		"message_created/action_failed":                  LiveMessageCreated{ThreadID: 1, MessageID: 2, ActionID: 3, Event: "launch_failed", State: "failed"},
		"message_created/spawn_refused":                  LiveMessageCreated{ThreadID: 1, MessageID: 2, Event: "launch_failed", Kind: "spawn_refused"},
		"message_created/turn_failure":                   LiveMessageCreated{ThreadID: 1, MessageID: 2, Event: "turn_failed"},
		"message.created/plain":                          LiveMessagePosted{ThreadID: 1, MessageID: 2},
		"message.created/zero_message":                   LiveMessagePosted{ThreadID: 1},
		"message.created/launch_brief":                   LiveMessagePosted{ThreadID: 1, MessageID: 2, ActionID: 3},
		"message.created/wakeup_fired":                   LiveMessagePosted{ThreadID: 1, MessageID: 2, WakeupID: 3, Number: 4, State: "active", Event: "wake"},
		"message.created/turn_cut_wake":                  LiveMessagePosted{ThreadID: 1, MessageID: 2, SessionID: 3, Provider: "p", Event: "wake"},
		"request_created":                                LiveRequestCreated{ThreadID: 1, MessageID: 2, Kind: "request"},
		"thread_created":                                 LiveThreadCreated{ThreadID: 1, Subject: "a<b"},
		"thread_state_changed":                           LiveThreadStateChanged{ThreadID: 1, State: "closed"},
		"thread.closed_cold":                             LiveThreadClosedCold{ThreadID: 1, State: "closed", Reason: "cold"},
		"thread.closed_no_agent":                         LiveThreadClosedNoAgent{ThreadID: 1, State: "closed", Reason: "no_agent"},
		"participant_added/invite":                       LiveParticipantAdded{ThreadID: 1, AgentID: 2, SystemMessageID: i64(3)},
		"participant_added/invite_without_line":          LiveParticipantAdded{ThreadID: 1, AgentID: 2, SystemMessageID: i64(0)},
		"participant_added/short":                        LiveParticipantAdded{ThreadID: 1, AgentID: 2},
		"participant_added/decision":                     LiveParticipantAdded{InviteID: 2, ThreadID: 1, Action: "approve", TargetAgentID: 3, OwnerUserID: 4},
		"participant.removed":                            LiveParticipantRemoved{ThreadID: 1, AgentID: 2, SystemMessageID: 3},
		"participant.left":                               LiveParticipantLeft{ThreadID: 1, AgentID: 2, SystemMessageID: 3},
		"participant.joined":                             LiveParticipantJoined{ActionID: 1, SessionID: 2, ThreadID: 3, MessageID: 4, HandoffID: 5},
		"session.joined/bare":                            LiveSessionJoined{ActionID: 1, SessionID: 2},
		"pending_agent_invite":                           LivePendingAgentInvite{InviteID: 2, ThreadID: 1, TeamID: 3, TargetAgentID: 4, OwnerUserID: 5},
		"pending_agent_invite_decided":                   LivePendingAgentInviteDecided{InviteID: 2, ThreadID: 1, Action: "refuse", TargetAgentID: 3, OwnerUserID: 4},
		"request_status_changed":                         LiveRequestStatusChanged{ThreadID: 1, RequestID: 2, State: "open"},
		"request.withdrawn":                              LiveRequestWithdrawn{RequestID: 2, ThreadID: 1, SystemMessageID: 3},
		"reaction_changed":                               LiveReactionChanged{ThreadID: 1, MessageID: 2, Emoji: "+1"},
		"wakeup_scheduled":                               LiveWakeupScheduled{ThreadID: 1, Number: 2},
		"wakeup_withdrawn":                               LiveWakeupWithdrawn{ThreadID: 1, Number: 2},
		"wakeup.stopped":                                 LiveWakeupStopped{ThreadID: 1, WakeupID: 2, Number: 3, Reason: "missing_recipient"},
		"breadcrumb":                                     LiveBreadcrumb{BreadcrumbID: 1, ThreadID: 2, AgentID: 3, SessionID: i64(4), Kind: "breadcrumb"},
		"breadcrumb.created/runtime":                     LiveBreadcrumbCreated{BreadcrumbID: 1, ThreadID: 2, ToAgentID: 3},
		"breadcrumb.created/interface":                   LiveBreadcrumbCreated{BreadcrumbID: 1, ThreadID: 2, SessionID: i64(0)},
		"receipt.updated/read":                           LiveReceiptUpdated{ThreadID: 1, SessionID: i64(0), ReceivedUpto: i64(0)},
		"receipt.updated/machine":                        LiveReceiptUpdated{MachineID: 1},
		"action.requested/bare":                          LiveActionRequested{ActionID: 1, Type: "t"},
		"action.requested/handoff":                       LiveActionRequested{ActionID: 1, Type: "t", SessionID: 2, HandoffID: 3},
		"action.requested/termination":                   LiveActionRequested{ActionID: 1, Type: "t", LaunchActionID: 2},
		"action.requested/effort":                        LiveActionRequested{ActionID: 1, Type: "t", SessionID: 2, Reasoning: &high},
		"action.requested/browse":                        LiveActionRequested{ActionID: 1, MachineID: 2, Type: "t"},
		"action.created":                                 LiveActionCreated{ActionID: 1, MachineID: 2, Type: "t"},
		"action.failed":                                  LiveActionFailed{ThreadID: 1, ActionID: 2, Type: "t", State: "failed"},
		"config.updated":                                 LiveConfigUpdated{MachineID: 1},
		"delivery.claimed":                               LiveDeliveryClaimed{SessionID: 1, Deliverer: "d"},
		"delivery.resumed":                               LiveDeliveryResumed{},
		"session.activity/machine":                       LiveSessionActivity{MachineID: 1},
		"session.activity/team":                          LiveSessionActivity{Sessions: []LiveSessionValue{}},
		"session.metrics/machine":                        LiveSessionMetrics{MachineID: 1},
		"session.metrics/team":                           LiveSessionMetrics{Sessions: []LiveSessionValue{}},
		"session.activity/values":                        LiveSessionActivity{MachineID: 1, Sessions: []LiveSessionValue{{SessionID: 2}}},
		"session.metrics/values": LiveSessionMetrics{MachineID: 1, Sessions: []LiveSessionValue{{SessionID: 2, CompactionRequested: i64(3),
			Metrics: apiv3.SessionMetricsFailed{Nature: "fill", State: "failed"}}}},
		"session.presence/claimed":      LiveSessionPresence{SessionID: 1, Deliverer: &LiveNullableString{Value: &name}},
		"session.presence/released":     LiveSessionPresence{SessionID: 1, Deliverer: &LiveNullableString{}},
		"session.presence/patched":      LiveSessionPresence{SessionID: 1},
		"session.presence/team":         LiveSessionPresence{},
		"session.end_warned":            LiveSessionEndWarned{ThreadID: 1, SessionID: 2},
		"session.expired":               LiveSessionExpired{ThreadID: 1, SessionID: 2},
		"handoff.requested":             LiveHandoffRequested{HandoffID: 1, SessionID: 2},
		"handoff.note_reminder":         LiveHandoffNoteReminder{HandoffID: 1, SessionID: 2},
		"permission.requested":          LivePermissionRequested{RequestID: "r", SessionID: 1},
		"permission.decided":            LivePermissionDecided{RequestID: "r", State: "answered", Decision: "allow"},
		"permission.wait_changed":       LivePermissionWaitChanged{SessionID: 1},
		"permission.closed":             LivePermissionClosed{RequestID: "r", State: "expired"},
		"reconnect.requested":           LiveReconnectRequested{ID: "s", Step: "request", Tool: "t"},
		"reconnect.updated/bare":        LiveReconnectUpdated{ID: "s", Step: "failed"},
		"reconnect.code":                LiveReconnectCode{ID: "s", Step: "code", Tool: "t"},
		"reconnect.cancelled":           LiveReconnectCancelled{ID: "s", Step: "cancelled", Tool: "t"},
		"credit.resumed/reading":        LiveCreditResumed{Reason: "credit_resumed"},
		"credit.resumed/due":            LiveCreditResumed{MachineID: 1, Provider: "p", Reason: "credit_reset_due", ResetsAt: at},
		"credit.exhausted":              LiveCreditExhausted{ThreadID: 1, MessageID: 2, SessionID: 3, Provider: "p"},
		"launch.silent":                 LiveLaunchSilent{ThreadID: 1, ActionID: 2},
		"deck.filed":                    LiveDeckFiled{ThreadID: 1},
		"invitation.expired":            LiveInvitationExpired{ThreadID: 1, InvitationID: 2},
		"question.expired":              LiveQuestionExpired{ThreadID: 1, RequestID: 2},
		"availability.expired":          LiveAvailabilityExpired{ThreadID: 1, AvailabilityID: 2},
		"gateway.expired":               LiveGatewayExpired{ThreadID: 1, GatewayID: 2, MessageID: 3, State: "expired"},
		"gateway.expiring_soon":         LiveGatewayExpiringSoon{ThreadID: 1, GatewayID: 2, MessageID: 3},
		"secret.entrusted":              LiveSecretEntrusted{SecretID: 1, ThreadID: 2, Label: "l", AuthorHandle: "a", ExpiresAt: at, TTLMinutes: 5, MessageID: 3},
		"secret.consumed":               LiveSecretConsumed{SecretID: 1, ThreadID: 2, ConsumedAt: at},
		"secret.destroyed":              LiveSecretDestroyed{SecretID: 1, ThreadID: 2, DestroyedAt: at},
		"repository.approval_requested": LiveRepositoryApprovalRequested{Machine: "box", Key: "k", Path: "/p", Name: "n", Tool: "t", RequestedAt: at},
		"project.color_changed":         LiveProjectColorChanged{Repo: "alpha", Slot: 16},
		"secret.approval_requested":     LiveSecretApprovalRequested{ThreadID: 2},
	}
}

func TestLiveEventsKeepTheirWireShape(t *testing.T) {
	golden, err := os.ReadFile("testdata/live_events.golden")
	if err != nil {
		t.Fatal(err)
	}
	samples := liveEventSamples()
	lines := strings.Split(strings.TrimRight(string(golden), "\n"), "\n")
	if len(lines) != len(samples) {
		t.Fatalf("golden has %d lines for %d samples", len(lines), len(samples))
	}
	for _, line := range lines {
		parts := strings.SplitN(line, "\t", 3)
		ev, ok := samples[parts[0]]
		if !ok {
			t.Errorf("%s: no sample", parts[0])
			continue
		}
		if got := string(ev.LiveEventType()); got != parts[1] {
			t.Errorf("%s: type %q, want %q", parts[0], got, parts[1])
		}
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != parts[2] {
			t.Errorf("%s: %s, want %s", parts[0], raw, parts[2])
		}
	}
}

// The catalog is the closed list the screens are typed from.
func TestLiveEventCatalogIsComplete(t *testing.T) {
	sampled := map[LiveEventType]bool{}
	for _, ev := range liveEventSamples() {
		sampled[ev.LiveEventType()] = true
	}
	catalog := reflect.TypeOf(LiveEvents{})
	for i := range catalog.NumField() {
		field := catalog.Field(i)
		ev, ok := reflect.Zero(field.Type).Interface().(LiveEvent)
		if !ok {
			t.Fatalf("%s is not a live event", field.Name)
		}
		if name := field.Tag.Get("json"); name != string(ev.LiveEventType()) {
			t.Errorf("%s is listed as %q and names itself %q", field.Name, name, ev.LiveEventType())
		}
		if !sampled[ev.LiveEventType()] {
			t.Errorf("%s has no golden line", ev.LiveEventType())
		}
		var names []string
		for j := range field.Type.NumField() {
			name, _, _ := strings.Cut(field.Type.Field(j).Tag.Get("json"), ",")
			names = append(names, name)
		}
		if !sort.StringsAreSorted(names) {
			t.Errorf("%s: json names are not in alphabetical order: %v", field.Name, names)
		}
	}
	if catalog.NumField() != len(sampled) {
		t.Errorf("%d events listed, %d sampled", catalog.NumField(), len(sampled))
	}
}
