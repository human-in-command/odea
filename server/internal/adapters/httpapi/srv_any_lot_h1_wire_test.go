package httpapi

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSrvAnyLotH1WireParity(t *testing.T) {
	t.Parallel()

	assertFrozenWire := func(t *testing.T, name string, dto any, wantJSON string) {
		t.Helper()
		got, err := json.Marshal(dto)
		if err != nil {
			t.Fatalf("%s: marshal dto: %v", name, err)
		}
		if string(got) != wantJSON {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, wantJSON)
		}
	}

	t.Run("pendingInviteDecidedJSON preserves state including empty and unknown", func(t *testing.T) {
		assertFrozenWire(t, "approved_thread", pendingInviteDecidedJSON{
			OK:        true,
			InviteID:  42,
			ThreadID:  7,
			State:     domain.PendingInviteStateApprovedThread,
			Action:    "approve_thread",
			Direction: "outbound",
		}, `{"ok":true,"invite_id":42,"thread_id":7,"state":"approved_thread","action":"approve_thread","direction":"outbound"}`)

		assertFrozenWire(t, "empty", pendingInviteDecidedJSON{
			OK:       true,
			InviteID: 42,
			ThreadID: 7,
		}, `{"ok":true,"invite_id":42,"thread_id":7,"state":"","action":"","direction":""}`)

		assertFrozenWire(t, "unknown", pendingInviteDecidedJSON{
			OK:       true,
			InviteID: 42,
			ThreadID: 7,
			State:    domain.PendingInviteState("legacy_state"),
		}, `{"ok":true,"invite_id":42,"thread_id":7,"state":"legacy_state","action":"","direction":""}`)
	})

	t.Run("pulseWakeupJSON preserves mode including on_message, empty, and unknown", func(t *testing.T) {
		assertFrozenWire(t, "on_message", pulseWakeupJSON{
			Mode:   domain.EffectiveWakeModeOnMessage,
			Source: "handoff",
			Yes:    true,
			Reason: "hibernated",
		}, `{"mode":"on_message","source":"handoff","yes":true,"reason":"hibernated"}`)

		assertFrozenWire(t, "empty", pulseWakeupJSON{},
			`{"mode":"","source":"","yes":false,"reason":""}`)

		assertFrozenWire(t, "unknown", pulseWakeupJSON{
			Mode: domain.EffectiveWakeMode("legacy_mode"),
		}, `{"mode":"legacy_mode","source":"","yes":false,"reason":""}`)
	})

	t.Run("uiOverviewSession preserves state and wake_mode including empty and unknown", func(t *testing.T) {
		base := uiOverviewSession{
			SessionID: 10,
			Code:      "s10",
			State:     domain.SessionStateWillNotAnswer,
			WakeMode:  domain.WakeModePush,
		}
		assertFrozenWire(t, "will_not_answer", base,
			`{"session_id":10,"code":"s10","role":null,"name":"","presence":null,"presence_note":null,"metrics":null,"model":null,"effort":null,"level":null,"requested_level":null,"in_turn":null,"warning_code":null,"agent_handle":"","agent_name":"","owner_display_name":"","is_mine":false,"repo":"","agent_type":"","color_slot":0,"color_hex":null,"liaisons":null,"state":"will_not_answer","answer":null,"hibernated":false,"hibernated_at":null,"delivery_blocked":null,"waiting":null,"started_at":"","ended_at":null,"wake_mode":"push","last_pulse_at":null,"waiting_until":null,"last_seen_at":"","messages":0,"recent":0,"threads":null,"handed_off":0,"chain":"","handoff_codes":null,"spaces":null,"all_spaces":false}`)

		base.State = ""
		base.WakeMode = ""
		assertFrozenWire(t, "empty", base,
			`{"session_id":10,"code":"s10","role":null,"name":"","presence":null,"presence_note":null,"metrics":null,"model":null,"effort":null,"level":null,"requested_level":null,"in_turn":null,"warning_code":null,"agent_handle":"","agent_name":"","owner_display_name":"","is_mine":false,"repo":"","agent_type":"","color_slot":0,"color_hex":null,"liaisons":null,"state":"","answer":null,"hibernated":false,"hibernated_at":null,"delivery_blocked":null,"waiting":null,"started_at":"","ended_at":null,"wake_mode":"","last_pulse_at":null,"waiting_until":null,"last_seen_at":"","messages":0,"recent":0,"threads":null,"handed_off":0,"chain":"","handoff_codes":null,"spaces":null,"all_spaces":false}`)

		base.State = domain.SessionState("legacy_state")
		base.WakeMode = domain.WakeMode("legacy_wake")
		assertFrozenWire(t, "unknown", base,
			`{"session_id":10,"code":"s10","role":null,"name":"","presence":null,"presence_note":null,"metrics":null,"model":null,"effort":null,"level":null,"requested_level":null,"in_turn":null,"warning_code":null,"agent_handle":"","agent_name":"","owner_display_name":"","is_mine":false,"repo":"","agent_type":"","color_slot":0,"color_hex":null,"liaisons":null,"state":"legacy_state","answer":null,"hibernated":false,"hibernated_at":null,"delivery_blocked":null,"waiting":null,"started_at":"","ended_at":null,"wake_mode":"legacy_wake","last_pulse_at":null,"waiting_until":null,"last_seen_at":"","messages":0,"recent":0,"threads":null,"handed_off":0,"chain":"","handoff_codes":null,"spaces":null,"all_spaces":false}`)
	})

	t.Run("threadDetailParticipantResponse preserves state including nil, empty, and unknown", func(t *testing.T) {
		assertFrozenWire(t, "will_not_answer", threadDetailParticipantResponse{
			Role:  domain.ParticipantRoleMember,
			State: httpx.PtrOf(domain.SessionState(domain.SessionStateWillNotAnswer)),
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":"will_not_answer","takeover_of":null,"warning_code":null}`)

		assertFrozenWire(t, "nil", threadDetailParticipantResponse{
			Role: domain.ParticipantRoleMember,
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":null,"takeover_of":null,"warning_code":null}`)

		assertFrozenWire(t, "unknown", threadDetailParticipantResponse{
			Role:  domain.ParticipantRoleMember,
			State: httpx.PtrOf(domain.SessionState("legacy_state")),
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":"legacy_state","takeover_of":null,"warning_code":null}`)
	})

	t.Run("InstallationEnrollResponse and uiNetworkMachine preserve kind including empty and unknown", func(t *testing.T) {
		assertFrozenWire(t, "enroll_machine", apiv3.InstallationEnrollResponse{
			Token:          "tok",
			Machine:        "pc",
			Kind:           apiv3.EnrollmentKindMachine,
			Replaced:       false,
			PublicationKey: "pk",
		}, `{"token":"tok","machine":"pc","kind":"machine","replaced":false,"publication_key":"pk"}`)

		assertFrozenWire(t, "enroll_empty", apiv3.InstallationEnrollResponse{},
			`{"token":"","machine":"","kind":"","replaced":false,"publication_key":""}`)

		assertFrozenWire(t, "enroll_unknown", apiv3.InstallationEnrollResponse{
			Kind: apiv3.EnrollmentKind("legacy_kind"),
		}, `{"token":"","machine":"","kind":"legacy_kind","replaced":false,"publication_key":""}`)

		assertFrozenWire(t, "network_machine", uiNetworkMachine{
			ID:     1,
			Name:   "pc",
			Kind:   domain.MachineKindMachine,
			Online: true,
		}, `{"id":1,"name":"pc","kind":"machine","online":true,"active_sessions":0}`)

		assertFrozenWire(t, "network_machine_unknown", uiNetworkMachine{
			ID:   1,
			Name: "pc",
			Kind: domain.MachineKind("legacy_kind"),
		}, `{"id":1,"name":"pc","kind":"legacy_kind","online":false,"active_sessions":0}`)
	})
}
