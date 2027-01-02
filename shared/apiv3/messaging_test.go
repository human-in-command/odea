package apiv3

import (
	"encoding/json"
	"testing"
)

func checkClosedList[T ~string](t *testing.T, name string, all []T, valid func(T) bool) {
	t.Helper()
	if len(all) == 0 {
		t.Fatalf("%s: All* returned empty slice", name)
	}
	for _, v := range all {
		if !valid(v) {
			t.Fatalf("%s(%q) invalid", name, v)
		}
	}
	if valid(T("unknown-invalid-value")) {
		t.Fatalf("%s(\"unknown-invalid-value\") must be invalid", name)
	}
}

func TestMessagingClosedLists(t *testing.T) {
	checkClosedList(t, "ThreadState", AllThreadStates(), ThreadState.Valid)
	checkClosedList(t, "ThreadAccess", AllThreadAccesses(), ThreadAccess.Valid)
	checkClosedList(t, "ThreadClosedReason", AllThreadClosedReasons(), ThreadClosedReason.Valid)
	checkClosedList(t, "ThreadTier", AllThreadTiers(), ThreadTier.Valid)
	checkClosedList(t, "ThreadType", AllThreadTypes(), ThreadType.Valid)
	checkClosedList(t, "ThreadEntry", AllThreadEntries(), ThreadEntry.Valid)
	checkClosedList(t, "ThreadMarkKind", AllThreadMarkKinds(), ThreadMarkKind.Valid)
	checkClosedList(t, "ParticipantRole", AllParticipantRoles(), ParticipantRole.Valid)
	checkClosedList(t, "WakeupState", AllWakeupStates(), WakeupState.Valid)
	checkClosedList(t, "DecisionKind", AllDecisionKinds(), DecisionKind.Valid)
	checkClosedList(t, "InviteStatus", AllInviteStatuses(), InviteStatus.Valid)
	checkClosedList(t, "InviteWarningCode", AllInviteWarningCodes(), InviteWarningCode.Valid)
	checkClosedList(t, "InvitePendingState", AllInvitePendingStates(), InvitePendingState.Valid)
	checkClosedList(t, "AnnouncementState", AllAnnouncementStates(), AnnouncementState.Valid)
	checkClosedList(t, "AnnouncementWireState", AllAnnouncementWireStates(), AnnouncementWireState.Valid)
	checkClosedList(t, "TaskDeliveryStatus", AllTaskDeliveryStatuses(), TaskDeliveryStatus.Valid)
}

func TestMessagingResponseRoundTrips(t *testing.T) {
	handle := "agent@host"
	subj := "Check"
	total := 1
	msg := Message{
		ID:       10,
		ThreadID: 5,
		Kind:     MessageKindMessage,
		Author:   &AgentIdentity{AgentType: "claude", Handle: &handle, Name: "agent"},
		Content:  "hello",
		Files:    []MessageFile{},
	}
	rawPost, err := json.Marshal(PostMessageResponse{
		Message:          msg,
		RecipientsStatus: []RecipientStatus{},
		Reminders:        []ConductReminder{{Rule: "goal", Line: "add goal"}},
		PendingDelivery:  []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotPostMap map[string]any
	if err := json.Unmarshal(rawPost, &gotPostMap); err != nil {
		t.Fatal(err)
	}
	if _, ok := gotPostMap["message"]; !ok {
		t.Fatalf("missing message key in %s", rawPost)
	}

	rawList, err := json.Marshal(ThreadListResponse{
		Items: []ThreadListItem{{
			ID:           5,
			Subject:      subj,
			State:        ThreadStateOpen,
			Tier:         ThreadTierFresh,
			Access:       ThreadAccessFree,
			Entry:        ThreadEntryParticipant,
			Participants: []ThreadListParticipant{},
			Spaces:       []string{},
		}},
		Total:      &total,
		Thresholds: ThreadThresholds{ThreadActiveMin: 10, ThreadIdleMin: 60},
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotList ThreadListResponse
	if err := json.Unmarshal(rawList, &gotList); err != nil {
		t.Fatal(err)
	}
	if len(gotList.Items) != 1 || gotList.Items[0].State != ThreadStateOpen || gotList.Total == nil || *gotList.Total != 1 {
		t.Fatalf("unexpected ThreadListResponse round-trip: %+v", gotList)
	}

	rawWake, err := json.Marshal(ListWakeupsResponse{
		ThreadID: 5,
		Items: []Wakeup{{
			ID:       1,
			ThreadID: 5,
			Number:   2,
			Body:     "check",
			State:    WakeupStateActive,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotWake ListWakeupsResponse
	if err := json.Unmarshal(rawWake, &gotWake); err != nil {
		t.Fatal(err)
	}
	if len(gotWake.Items) != 1 || gotWake.Items[0].State != WakeupStateActive {
		t.Fatalf("unexpected ListWakeupsResponse round-trip: %+v", gotWake)
	}

	rawDeliver, err := json.Marshal(DeliverTaskResponse{
		Status:    TaskDeliveryStatusDelivered,
		ThreadID:  5,
		MessageID: 10,
		Message:   msg,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotDeliverMap map[string]any
	if err := json.Unmarshal(rawDeliver, &gotDeliverMap); err != nil {
		t.Fatal(err)
	}
	if gotDeliverMap["status"] != string(TaskDeliveryStatusDelivered) {
		t.Fatalf("unexpected DeliverTaskResponse status: %v", gotDeliverMap)
	}
}
