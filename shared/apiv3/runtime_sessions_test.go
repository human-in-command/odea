package apiv3

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRuntimeEnumsValidAndAll(t *testing.T) {
	t.Parallel()
	checkEnum := func(name string, vals []string, valid func(string) bool) {
		if len(vals) == 0 {
			t.Fatalf("%s: empty All list", name)
		}
		for _, v := range vals {
			if !valid(v) {
				t.Errorf("%s: %q should be valid", name, v)
			}
		}
		if valid("unknown-invalid-value") {
			t.Errorf("%s: unknown value should be invalid", name)
		}
	}

	asStrings := func(in []ToolAccountState) []string {
		out := make([]string, len(in))
		for i, v := range in {
			out[i] = string(v)
		}
		return out
	}
	checkEnum("ToolAccountState", asStrings(AllToolAccountStates()), func(s string) bool { return ToolAccountState(s).Valid() })

	check := func(name string, ok bool, bad bool) {
		if !ok {
			t.Errorf("%s: all values should be valid", name)
		}
		if bad {
			t.Errorf("%s: invalid value reported valid", name)
		}
	}
	for _, v := range AllToolAccountTypes() {
		check("ToolAccountType", v.Valid(), ToolAccountType("x").Valid())
	}
	for _, v := range AllCapabilityAnswerStates() {
		check("CapabilityAnswerState", v.Valid(), CapabilityAnswerState("x").Valid())
	}
	for _, v := range AllCapabilityEntryKinds() {
		check("CapabilityEntryKind", v.Valid(), CapabilityEntryKind("x").Valid())
	}
	for _, v := range AllCapabilityLevels() {
		check("CapabilityLevel", v.Valid(), CapabilityLevel("x").Valid())
	}
	for _, v := range AllCapabilitiesSources() {
		check("CapabilitiesSource", v.Valid(), CapabilitiesSource("x").Valid())
	}
	for _, v := range AllWakeupSources() {
		check("WakeupSource", v.Valid(), WakeupSource("x").Valid())
	}
	for _, v := range AllQuotaUnits() {
		check("QuotaUnit", v.Valid(), QuotaUnit("x").Valid())
	}
	for _, v := range AllMachineKinds() {
		check("MachineKind", v.Valid(), MachineKind("x").Valid())
	}
	for _, v := range AllEffectiveWakeModes() {
		check("EffectiveWakeMode", v.Valid(), EffectiveWakeMode("x").Valid())
	}
	for _, v := range AllPulseStates() {
		check("PulseState", v.Valid(), PulseState("x").Valid())
	}
	for _, v := range AllHandoffStates() {
		check("HandoffState", v.Valid(), HandoffState("x").Valid())
	}
	for _, v := range AllHandoffTriggers() {
		check("HandoffTrigger", v.Valid(), HandoffTrigger("x").Valid())
	}
	for _, v := range AllHandoffReturnStates() {
		check("HandoffReturnState", v.Valid(), HandoffReturnState("x").Valid())
	}
	for _, v := range AllTerminateModes() {
		check("TerminateMode", v.Valid(), TerminateMode("x").Valid())
	}
	for _, v := range AllAgentFeedbackStatuses() {
		check("AgentFeedbackStatus", v.Valid(), AgentFeedbackStatus("x").Valid())
	}
}

func TestSessionMetricsViewRoundTrip(t *testing.T) {
	t.Parallel()
	model := "claude-opus"
	used := 430000
	maxWin := 1000000
	pct := 43
	inTurn := false
	age := 30
	reason := "local db silent"
	at := "2026-12-20T10:00:00Z"

	measured := SessionCapabilitiesResponse{
		SessionID: 42,
		Code:      "ab12",
		Handle:    "a@m",
		AgentType: "claude-code",
		WakeMode:  WakeModePush,
		Wakeup:    SessionWakeupSummary{Mode: WakeModePush, Source: WakeupSourceConnector, Yes: true},
		Launched:  []SessionLaunchedItem{},
		Metrics: SessionMetricsMeasured{
			Model:       &model,
			Nature:      "fill",
			State:       "ok",
			ContextUsed: &used,
			ContextMax:  &maxWin,
			Percent:     &pct,
			InTurn:      &inTurn,
			AgeS:        &age,
			MeasuredAt:  &at,
		},
	}
	b, err := json.Marshal(measured)
	if err != nil {
		t.Fatal(err)
	}
	var got SessionCapabilitiesResponse
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	m, ok := got.Metrics.(SessionMetricsMeasured)
	if !ok || m.Percent == nil || *m.Percent != 43 || m.Model == nil || *m.Model != model {
		t.Fatalf("measured round-trip = %#v", got.Metrics)
	}
	b2, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(b2) {
		t.Fatalf("measured bytes mismatch:\ngot:  %s\nwant: %s", b2, b)
	}

	failed := SessionCapabilitiesResponse{
		SessionID: 43,
		Launched:  []SessionLaunchedItem{},
		Metrics: SessionMetricsFailed{
			Nature:     "fill",
			State:      "failed",
			Reason:     &reason,
			MeasuredAt: &at,
		},
	}
	fb, err := json.Marshal(failed)
	if err != nil {
		t.Fatal(err)
	}
	var gotFailed SessionCapabilitiesResponse
	if err := json.Unmarshal(fb, &gotFailed); err != nil {
		t.Fatal(err)
	}
	fm, ok := gotFailed.Metrics.(SessionMetricsFailed)
	if !ok || fm.Reason == nil || *fm.Reason != reason {
		t.Fatalf("failed round-trip = %#v", gotFailed.Metrics)
	}
	fb2, err := json.Marshal(gotFailed)
	if err != nil {
		t.Fatal(err)
	}
	if string(fb) != string(fb2) {
		t.Fatalf("failed bytes mismatch:\ngot:  %s\nwant: %s", fb2, fb)
	}
}

func TestRuntimeSessionsRoundTrip(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	tid := int64(42)
	cur := int64(99)
	mv := SessionMetricsView(SessionMetricsMeasured{Nature: "fill", State: "ok"})

	cases := []struct {
		name string
		val  any
		new  func() any
	}{
		{
			name: "machines_overview",
			val: MachinesOverviewResponse{
				VocabularyVersion: 2,
				Now:               ts.Format(time.RFC3339Nano),
				Machines: []MachineOverview{{
					ID:           1,
					Machine:      "host",
					Kind:         MachineKindMachine,
					System:       json.RawMessage(`{"os":"linux","version":"24.04","arch":"amd64"}`),
					Capabilities: map[string]CapabilityEntry{},
					Roots:        []string{},
					Installations: []MachineInstallation{{
						ID:                10,
						Tool:              "claude-code",
						State:             ToolAccountStateConfirmed,
						Capabilities:      map[string]CapabilityEntry{},
						Declaration:       map[string]json.RawMessage{},
						ModelDescriptions: map[string]ModelDescription{"m1": {Rank: 20}},
					}},
					Sessions:     []MachineSessionItem{{SessionID: 7, Code: "x", State: SessionStateListening, WakeMode: WakeModePush, Metrics: mv}},
					Repositories: []MachineRepository{},
					ToolAccounts: []int64{},
				}},
				ToolAccounts: []OverviewToolAccount{},
			},
			new: func() any { return &MachinesOverviewResponse{} },
		},
		{
			name: "pulse_response",
			val: PulseResponse{
				Items: []PulseAgentItem{{
					Handle: "a@m",
					State:  SessionStateListening,
					Sessions: []PulseSession{{
						SessionID:     7,
						Code:          "x",
						State:         SessionStateListening,
						WakeMode:      WakeModePush,
						EffectiveMode: EffectiveWakeModePush,
						RelaunchState: RelaunchStateNone,
						Metrics:       &mv,
						Spaces:        []string{},
					}},
				}},
				Machines: []PulseMachine{{Machine: "m", Kind: MachineKindMachine, Agents: []string{"a@m"}}},
				Trees:    []PulsePersonTree{},
			},
			new: func() any { return &PulseResponse{} },
		},
		{
			name: "launch_result",
			val: LaunchResult{
				ID:       10,
				State:    ActionStateRequested,
				Action:   Action{ID: 10, State: ActionStateRequested, RequesterKind: RequesterKindAgent},
				ActionID: 10,
				Tool:     "claude-code",
				Model:    "m1",
				ThreadID: &tid,
			},
			new: func() any { return &LaunchResult{} },
		},
		{
			name: "terminate_action",
			val: TerminateLaunchActionResponse{
				Action:   Action{ID: 11, State: ActionStateRequested, RequesterKind: RequesterKindAgent},
				ActionID: 11,
				Launch:   10,
			},
			new: func() any { return &TerminateLaunchActionResponse{} },
		},
		{
			name: "terminate_session",
			val: TerminateSessionResponse{
				Action:    Action{ID: 12, State: ActionStateRequested, RequesterKind: RequesterKindAgent},
				ActionID:  12,
				SessionID: 7,
				Mode:      TerminateModeProcess,
			},
			new: func() any { return &TerminateSessionResponse{} },
		},
		{
			name: "handoff_request",
			val: HandoffRequestResponse{
				Handoff: Handoff{ID: 5, SessionID: 7, AgentID: 2, State: HandoffStateNote, RequesterKind: RequesterKindAgent, TriggerKind: HandoffTriggerManual},
				ID:      5,
				Line:    "writing note",
			},
			new: func() any { return &HandoffRequestResponse{} },
		},
		{
			name: "handoff_deposit",
			val: HandoffDepositResponse{
				Handoff: Handoff{ID: 5, SessionID: 7, AgentID: 2, State: HandoffStateLaunch, RequesterKind: RequesterKindAgent, TriggerKind: HandoffTriggerManual},
				Line:    "queued",
			},
			new: func() any { return &HandoffDepositResponse{} },
		},
		{
			name: "served_welcome",
			val: SessionServedWelcomeResponse{
				SessionID: 7, Tool: "claude-code", Source: "startup", Body: "hello", Characters: 5, Bytes: 5, MaxCharacters: 24000, ServedAt: ts.Format(time.RFC3339Nano),
			},
			new: func() any { return &SessionServedWelcomeResponse{} },
		},
		{
			name: "set_effort",
			val: SetSessionEffortResponse{
				ID: 15, ActionID: 15, State: ActionStateRequested, SessionID: 7, Reasoning: "high",
			},
			new: func() any { return &SetSessionEffortResponse{} },
		},
		{
			name: "send_breadcrumb",
			val: SendBreadcrumbResponse{
				ID: 3, Kind: BreadcrumbKindSignal, Line: "hi", ThreadID: &tid, To: "b@m", CreatedAt: ts.Format(time.RFC3339Nano),
			},
			new: func() any { return &SendBreadcrumbResponse{} },
		},
		{
			name: "breadcrumbs_page",
			val: BreadcrumbsPageResponse{
				HasMore:    true,
				Items:      []BreadcrumbItem{{ID: 3, Kind: BreadcrumbKindSignal, Line: "hi", ThreadID: &tid, CreatedAt: ts.Format(time.RFC3339Nano)}},
				NextCursor: &cur,
			},
			new: func() any { return &BreadcrumbsPageResponse{} },
		},
		{
			name: "agent_feedback",
			val: AgentFeedback{
				ID: 19, ActorHandle: "a@m", Category: "friction", Title: "Clarify", Status: AgentFeedbackStatusOpen, CreatedAt: ts, UpdatedAt: ts,
			},
			new: func() any { return &AgentFeedback{} },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b1, err := json.Marshal(tc.val)
			if err != nil {
				t.Fatal(err)
			}
			dst := tc.new()
			if err := json.Unmarshal(b1, dst); err != nil {
				t.Fatalf("unmarshal %s: %v", b1, err)
			}
			b2, err := json.Marshal(dst)
			if err != nil {
				t.Fatal(err)
			}
			if string(b1) != string(b2) {
				t.Fatalf("round-trip mismatch:\ngot:  %s\nwant: %s", b2, b1)
			}
		})
	}
}
