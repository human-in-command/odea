package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func updatableRequest() ToolUpdateRequest {
	return ToolUpdateRequest{
		Machine: "host-a", Tool: "tool-a", Installed: "1.2.0", Available: "1.10.0", Online: true,
		Capabilities: []byte(`{"present":{"odea/host.tool.update":{}}}`),
	}
}

func assertToolUpdateRefusal(t *testing.T, request ToolUpdateRequest, code apiv3.RefusalCode) {
	t.Helper()
	refusal := CheckToolUpdateRequest(request)
	if refusal == nil || refusal.Code != code || refusal.Why == "" || refusal.WhatToDo == "" {
		t.Fatalf("refusal = %+v, want code %q with why and what_to_do", refusal, code)
	}
}

func TestToolUpdateRequestAllowed(t *testing.T) {
	t.Parallel()
	if refusal := CheckToolUpdateRequest(updatableRequest()); refusal != nil {
		t.Fatalf("refusal = %+v", refusal)
	}
}

func TestToolUpdateRefusedWithoutCapability(t *testing.T) {
	t.Parallel()
	request := updatableRequest()
	request.Capabilities = []byte(`{"missing":{"odea/host.tool.update":"installed by the system"}}`)
	assertToolUpdateRefusal(t, request, apiv3.CodeToolUpdateUnsupported)
}

func TestToolUpdateRefusedWhenMachineAway(t *testing.T) {
	t.Parallel()
	request := updatableRequest()
	request.Online = false
	assertToolUpdateRefusal(t, request, apiv3.CodeMachineAway)
}

func TestToolUpdateRefusedWithoutNewerVersion(t *testing.T) {
	t.Parallel()
	for _, available := range []string{"", "1.2.0", "1.1.9", "unreadable"} {
		request := updatableRequest()
		request.Available = available
		assertToolUpdateRefusal(t, request, apiv3.CodeNoNewerVersion)
	}
}

func TestReadAvailableVersion(t *testing.T) {
	t.Parallel()
	if version, checked := ReadAvailableVersion(" v2.0.1 ", "2026-01-02T03:04:05Z"); version != "2.0.1" || checked == nil {
		t.Fatalf("read = %q, %v", version, checked)
	}
	for _, input := range [][2]string{{"", "2026-01-02T03:04:05Z"}, {"2.0.1", ""}, {"latest", "2026-01-02T03:04:05Z"}} {
		if version, checked := ReadAvailableVersion(input[0], input[1]); version != "" || checked != nil {
			t.Errorf("read %q = %q, %v", input, version, checked)
		}
	}
}

func TestToolUpdateOutcome(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, state, wantState string
		reported               apiv3.ToolUpdateResult
		wantCause              apiv3.ToolUpdateFailure
	}{
		{"updated", ActionStateDone, ActionStateDone, apiv3.ToolUpdateResult{VersionAfter: "1.1.0"}, ""},
		{"same version", ActionStateDone, ActionStateFailed, apiv3.ToolUpdateResult{VersionAfter: "1.0.0"}, apiv3.ToolUpdateVersionUnchanged},
		{"no version", ActionStateDone, ActionStateFailed, apiv3.ToolUpdateResult{}, apiv3.ToolUpdateFailed},
		{"busy", ActionStateFailed, ActionStateFailed, apiv3.ToolUpdateResult{Cause: apiv3.ToolUpdateToolBusy}, apiv3.ToolUpdateToolBusy},
		{"rejected", ActionStateRejected, ActionStateFailed, apiv3.ToolUpdateResult{Cause: "other"}, apiv3.ToolUpdateFailed},
	}
	for _, testCase := range cases {
		state, outcome := ToolUpdateOutcome(testCase.state, "1.0.0", testCase.reported)
		if state != testCase.wantState || outcome.Cause != testCase.wantCause || outcome.VersionBefore != "1.0.0" {
			t.Errorf("%s: %q %+v", testCase.name, state, outcome)
		}
	}
}

func TestReadToolUpdate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		state, result string
		want          apiv3.ToolUpdateProgress
	}{
		{ActionStateRequested, "", apiv3.ToolUpdateProgress{ActionID: 7, State: apiv3.ActionStateRequested}},
		{ActionStateInProgress, "", apiv3.ToolUpdateProgress{ActionID: 7, State: apiv3.ActionStateInProgress}},
		{ActionStateDone, `{"version_after":"2.0.0"}`, apiv3.ToolUpdateProgress{ActionID: 7, State: apiv3.ActionStateDone, VersionAfter: "2.0.0"}},
		{ActionStateFailed, `{"cause":"tool_busy"}`, apiv3.ToolUpdateProgress{ActionID: 7, State: apiv3.ActionStateFailed, Cause: apiv3.ToolUpdateToolBusy}},
		{ActionStateCancelled, "", apiv3.ToolUpdateProgress{ActionID: 7, State: apiv3.ActionStateFailed, Cause: apiv3.ToolUpdateFailed}},
	}
	for _, testCase := range cases {
		if got := ReadToolUpdate(7, testCase.state, []byte(testCase.result)); got != testCase.want {
			t.Errorf("%s: %+v, want %+v", testCase.state, got, testCase.want)
		}
	}
}
