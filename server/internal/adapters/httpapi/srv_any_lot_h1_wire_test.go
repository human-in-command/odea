package httpapi

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func TestSrvAnyLotH1WireParity(t *testing.T) {
	t.Parallel()

	assertRawParity := func(t *testing.T, name string, newVal any, oldVal any) {
		t.Helper()
		got, err := json.Marshal(newVal)
		if err != nil {
			t.Fatalf("%s: marshal new: %v", name, err)
		}
		want, err := json.Marshal(oldVal)
		if err != nil {
			t.Fatalf("%s: marshal old: %v", name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, want)
		}
	}

	t.Run("EnrollmentKind preserves unknown and empty/null forms", func(t *testing.T) {
		newResp := struct {
			Kind domain.EnrollmentKind `json:"kind"`
		}{Kind: domain.EnrollmentKind("legacy_kind")}
		oldResp := struct {
			Kind string `json:"kind"`
		}{Kind: "legacy_kind"}
		assertRawParity(t, "EnrollmentKind legacy", newResp, oldResp)

		// Empty value
		newRespEmpty := struct {
			Kind domain.EnrollmentKind `json:"kind"`
		}{Kind: domain.EnrollmentKind("")}
		oldRespEmpty := struct {
			Kind string `json:"kind"`
		}{Kind: ""}
		assertRawParity(t, "EnrollmentKind empty", newRespEmpty, oldRespEmpty)
	})

	t.Run("MachineKind preserves unknown and empty/null forms", func(t *testing.T) {
		newKind := struct {
			Kind domain.MachineKind `json:"kind"`
		}{Kind: domain.MachineKind("legacy_kind")}
		oldKind := struct {
			Kind string `json:"kind"`
		}{Kind: "legacy_kind"}
		assertRawParity(t, "MachineKind legacy", newKind, oldKind)

		newKindEmpty := struct {
			Kind domain.MachineKind `json:"kind"`
		}{Kind: domain.MachineKind("")}
		oldKindEmpty := struct {
			Kind string `json:"kind"`
		}{Kind: ""}
		assertRawParity(t, "MachineKind empty", newKindEmpty, oldKindEmpty)
	})

	t.Run("ToolAccountState preserves unknown and empty/null forms", func(t *testing.T) {
		newState := struct {
			State domain.ToolAccountState `json:"state"`
		}{State: domain.ToolAccountState("legacy_state")}
		oldState := struct {
			State string `json:"state"`
		}{State: "legacy_state"}
		assertRawParity(t, "ToolAccountState legacy", newState, oldState)

		newStateEmpty := struct {
			State domain.ToolAccountState `json:"state"`
		}{State: domain.ToolAccountState("")}
		oldStateEmpty := struct {
			State string `json:"state"`
		}{State: ""}
		assertRawParity(t, "ToolAccountState empty", newStateEmpty, oldStateEmpty)
	})

	t.Run("QuotaReliability preserves unknown and empty/null forms", func(t *testing.T) {
		newRel := struct {
			Reliability domain.QuotaReliability `json:"reliability"`
		}{Reliability: domain.QuotaReliability("legacy_rel")}
		oldRel := struct {
			Reliability string `json:"reliability"`
		}{Reliability: "legacy_rel"}
		assertRawParity(t, "QuotaReliability legacy", newRel, oldRel)

		newRelEmpty := struct {
			Reliability domain.QuotaReliability `json:"reliability"`
		}{Reliability: domain.QuotaReliability("")}
		oldRelEmpty := struct {
			Reliability string `json:"reliability"`
		}{Reliability: ""}
		assertRawParity(t, "QuotaReliability empty", newRelEmpty, oldRelEmpty)
	})

	t.Run("CapabilityAnswerState preserves unknown and empty/null forms", func(t *testing.T) {
		newState := struct {
			State domain.CapabilityAnswerState `json:"state"`
		}{State: domain.CapabilityAnswerState("legacy_state")}
		oldState := struct {
			State string `json:"state"`
		}{State: "legacy_state"}
		assertRawParity(t, "CapabilityAnswerState legacy", newState, oldState)

		newStateEmpty := struct {
			State domain.CapabilityAnswerState `json:"state"`
		}{State: domain.CapabilityAnswerState("")}
		oldStateEmpty := struct {
			State string `json:"state"`
		}{State: ""}
		assertRawParity(t, "CapabilityAnswerState empty", newStateEmpty, oldStateEmpty)
	})

	t.Run("UsageWindowName preserves unknown and empty/null forms", func(t *testing.T) {
		newWin := struct {
			Window domain.UsageWindowName `json:"window"`
		}{Window: domain.UsageWindowName("legacy_window")}
		oldWin := struct {
			Window string `json:"window"`
		}{Window: "legacy_window"}
		assertRawParity(t, "UsageWindowName legacy", newWin, oldWin)

		newWinEmpty := struct {
			Window domain.UsageWindowName `json:"window"`
		}{Window: domain.UsageWindowName("")}
		oldWinEmpty := struct {
			Window string `json:"window"`
		}{Window: ""}
		assertRawParity(t, "UsageWindowName empty", newWinEmpty, oldWinEmpty)
	})

	t.Run("SessionEndMode preserves unknown and empty/null forms", func(t *testing.T) {
		newMode := struct {
			Mode domain.SessionEndMode `json:"mode"`
		}{Mode: domain.SessionEndMode("legacy_mode")}
		oldMode := struct {
			Mode string `json:"mode"`
		}{Mode: "legacy_mode"}
		assertRawParity(t, "SessionEndMode legacy", newMode, oldMode)

		newModeEmpty := struct {
			Mode domain.SessionEndMode `json:"mode"`
		}{Mode: domain.SessionEndMode("")}
		oldModeEmpty := struct {
			Mode string `json:"mode"`
		}{Mode: ""}
		assertRawParity(t, "SessionEndMode empty", newModeEmpty, oldModeEmpty)
	})

	t.Run("CognitiveLevel preserves unknown and empty/null forms", func(t *testing.T) {
		newLevel := struct {
			Level domain.CognitiveLevel `json:"level"`
		}{Level: domain.CognitiveLevel("legacy_level")}
		oldLevel := struct {
			Level string `json:"level"`
		}{Level: "legacy_level"}
		assertRawParity(t, "CognitiveLevel legacy", newLevel, oldLevel)

		newLevelEmpty := struct {
			Level domain.CognitiveLevel `json:"level"`
		}{Level: domain.CognitiveLevel("")}
		oldLevelEmpty := struct {
			Level string `json:"level"`
		}{Level: ""}
		assertRawParity(t, "CognitiveLevel empty", newLevelEmpty, oldLevelEmpty)
	})

	t.Run("GatewayState preserves unknown and empty/null forms", func(t *testing.T) {
		newState := struct {
			State domain.GatewayState `json:"state"`
		}{State: domain.GatewayState("legacy_state")}
		oldState := struct {
			State string `json:"state"`
		}{State: "legacy_state"}
		assertRawParity(t, "GatewayState legacy", newState, oldState)

		newStateEmpty := struct {
			State domain.GatewayState `json:"state"`
		}{State: domain.GatewayState("")}
		oldStateEmpty := struct {
			State string `json:"state"`
		}{State: ""}
		assertRawParity(t, "GatewayState empty", newStateEmpty, oldStateEmpty)
	})
}
