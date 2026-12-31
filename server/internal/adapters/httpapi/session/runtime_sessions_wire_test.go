package session_test

import (
	"encoding/json"
	"testing"
	"time"

	"odea/shared/apiv3"
)

// TestRuntimeSessionsWireBytes freezes the exact JSON wire bytes for Lot 4
// runtime session, machine, launch/handoff/terminate, pulse, breadcrumb, and
// feedback responses after sharing them via shared/apiv3.
func TestRuntimeSessionsWireBytes(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	tsStr := ts.Format(time.RFC3339Nano)
	tid := int64(42)
	sid := int64(7)
	cur := int64(99)
	used := 430000
	maxWin := 1000000
	pct := 43
	age := 30
	inTurn := false
	util := 12.5
	ver := "2.1.0"
	model := "claude-opus"
	role := "Dev"
	src := apiv3.CapabilitiesSourceConnector
	reason := "local db silent"
	until := "2026-12-20T12:00:00Z"
	warn := "thread_zdr"

	t.Run("machines_overview", func(t *testing.T) {
		mv := apiv3.SessionMetricsView(apiv3.SessionMetricsMeasured{
			Model:       &model,
			Nature:      "fill",
			State:       "ok",
			ContextUsed: &used,
			ContextMax:  &maxWin,
			Percent:     &pct,
			InTurn:      &inTurn,
			AgeS:        &age,
		})
		got, err := json.Marshal(apiv3.MachinesOverviewResponse{
			VocabularyVersion: 2,
			Now:               tsStr,
			Machines: []apiv3.MachineOverview{{
				ID:        1,
				Machine:   "host",
				Mine:      true,
				Kind:      apiv3.MachineKindMachine,
				System:    json.RawMessage(`{"os":"linux","version":"24.04","arch":"amd64"}`),
				Connector: &apiv3.MachineConnector{Version: "1.0.0", Alive: true},
				Capabilities: map[string]apiv3.CapabilityEntry{
					"odea/host.fs.browse": {State: apiv3.CapabilityAnswerYes, Kind: apiv3.CapabilityEntryKindYes, Level: apiv3.CapabilityLevelMachine},
				},
				Roots: []string{"/ws"},
				Installations: []apiv3.MachineInstallation{{
					ID:                10,
					Tool:              "claude-code",
					Version:           &ver,
					State:             apiv3.ToolAccountStateConfirmed,
					Capabilities:      map[string]apiv3.CapabilityEntry{},
					Declaration:       map[string]json.RawMessage{"models": json.RawMessage(`[{"id":"m1","default":true}]`)},
					ModelDescriptions: map[string]apiv3.ModelDescription{"m1": {Rank: 20}},
					CompatStatus:      "supported",
					Family:            "claude",
					Level:             3,
				}},
				Sessions: []apiv3.MachineSessionItem{{
					SessionID:         sid,
					Code:              "ab12",
					Handle:            "a@host",
					AgentType:         "claude-code",
					WakeMode:          apiv3.WakeModePush,
					Wakeup:            apiv3.MachineWakeup{Mode: apiv3.WakeModePush, Source: "connector", Yes: true},
					VocabularyVersion: 2,
					Capabilities:      map[string]json.RawMessage{},
					Metrics:           mv,
					Role:              &role,
					Repo:              "odea",
					Adapter:           "claude-code",
					Name:              "a",
					Machine:           "host",
					State:             apiv3.SessionStateListening,
					StartedAt:         tsStr,
					LastSeenAt:        tsStr,
				}},
				Repositories: []apiv3.MachineRepository{},
				ToolAccounts: []int64{},
			}},
			ToolAccounts: []apiv3.OverviewToolAccount{{
				ID:                   5,
				Provider:             "anthropic",
				ProviderLabel:        "Anthropic",
				Label:                "Work",
				Type:                 apiv3.ToolAccountTypeSubscription,
				BillingTier:          apiv3.BillingTierPaid,
				DetectedBillingTier:  apiv3.BillingTierPaid,
				EffectiveBillingTier: apiv3.BillingTierPaid,
				AccessMode:           apiv3.AccessModeLogin,
				CredentialCustody:    apiv3.CredentialCustodyExternalTool,
				CredentialState:      apiv3.CredentialStateUnverified,
				CreatedAt:            tsStr,
				QuotaReadable:        apiv3.QuotaReadable{State: apiv3.CapabilityAnswerYes},
				Machines:             []apiv3.ToolAccountMachineEntry{},
				Attached:             []apiv3.OverviewAlias{},
				Quotas:               []apiv3.OverviewQuota{},
				Declaration:          map[string]json.RawMessage{},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"vocabulary_version":2,"now":"2026-12-20T10:00:00Z","machines":[{"id":1,"machine":"host","mine":true,"kind":"machine","system":{"os":"linux","version":"24.04","arch":"amd64"},"connector":{"version":"1.0.0","fingerprint":"","contract":null,"declared_at":null,"seen_at":null,"alive":true},"access_cut":false,"capabilities":{"odea/host.fs.browse":{"state":"yes","kind":"yes","reason":null,"reason_code":null,"level":"machine"}},"roots":["/ws"],"inventory":null,"installations":[{"id":10,"tool":"claude-code","version":"2.1.0","state":"confirmed","tool_account_id":null,"capabilities":{},"declaration":{"models":[{"id":"m1","default":true}]},"agora_model":null,"model_descriptions":{"m1":{"rank":20}},"measured_at":null,"tested_min_version":null,"tested_max_version":null,"compat_status":"supported","family":"claude","level":3,"deprecated":false}],"sessions":[{"session_id":7,"code":"ab12","handle":"a@host","agent_type":"claude-code","wake_mode":"push","wakeup":{"mode":"push","source":"connector","yes":true,"reason":""},"waiting":null,"vocabulary_version":2,"declaration":null,"source":null,"capabilities":{},"metrics":{"model":"claude-opus","nature":"fill","state":"ok","reason":null,"context_used":430000,"context_max":1000000,"context_max_source":null,"context_max_reliability":null,"context_max_note":null,"percent":43,"in_turn_measured":null,"in_turn":false,"measured_at":null,"measured_for":null,"age_s":30,"stale":false,"value_stale":false},"role":"Dev","repo":"odea","adapter":"claude-code","color_slot":0,"color_hex":null,"name":"a","machine":"host","state":"listening","presence":null,"presence_note":null,"presence_at":null,"started_at":"2026-12-20T10:00:00Z","last_seen_at":"2026-12-20T10:00:00Z","tool_account_id":null,"provider":null,"account_label":null,"model":null,"shell":null}],"repositories":[],"missing_repositories":0,"repositories_to_check":0,"to_confirm":0,"tool_accounts":[]}],"tool_accounts":[{"id":5,"provider":"anthropic","provider_label":"Anthropic","label":"Work","type":"subscription","billing_tier":"paid","detected_billing_tier":"paid","billing_tier_override":null,"effective_billing_tier":"paid","access_mode":"login","credential_custody":"external_tool","credential_state":"unverified","billing_tier_override_at":null,"preferred_tool":null,"prompt_cache_ttl":null,"unused_credit":null,"at_zero":null,"created_at":"2026-12-20T10:00:00Z","plan":null,"manual_only":false,"suspended":false,"auto_pick":false,"filling_known":false,"zdr":"","supervised":false,"stable_identifier":false,"local_to":null,"main":null,"quota_readable":{"state":"yes","code":null,"reason":null},"machines":[],"attached":[],"quotas":[],"declaration":{}}]}`
		if string(got) != want {
			t.Fatalf("machines got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("session_capabilities_and_served_welcome_and_effort", func(t *testing.T) {
		gotCaps, err := json.Marshal(apiv3.SessionCapabilitiesResponse{
			AgentType:    "claude-code",
			Capabilities: map[string]apiv3.CapabilityEntry{},
			Code:         "ab12",
			Effort:       &apiv3.SessionEffortSummary{Level: "high", Source: "measured"},
			Handle:       "a@host",
			Launched:     []apiv3.SessionLaunchedItem{{ActionID: 50, Declared: true, Since: tsStr, LastActivity: tsStr, Thread: &apiv3.SessionLaunchedThread{ID: tid, Subject: "Lot 4"}}},
			Metrics:      apiv3.SessionMetricsFailed{Nature: "fill", State: "failed", Reason: &reason, MeasuredAt: &tsStr},
			Quota: &apiv3.SessionQuotaSummary{
				Provider:    "anthropic",
				ToolAccount: "Work",
				Windows:     []apiv3.SessionQuotaWindow{{MeasuredAt: tsStr, Scope: "model", Unit: apiv3.QuotaUnitPercent, Utilization: &util, Window: "5h"}},
			},
			SessionID:         sid,
			Source:            &src,
			Usage:             &apiv3.SessionUsageSummary{At: &tsStr, Input: 10, Output: 20, CacheWriteMeasure: apiv3.MeasureNotReported, RequestsMeasure: apiv3.MeasureNotReported},
			VocabularyVersion: 2,
			WakeMode:          apiv3.WakeModePush,
			Wakeup:            apiv3.SessionWakeupSummary{Mode: apiv3.WakeModePush, Source: apiv3.WakeupSourceConnector, Yes: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantCaps := `{"agent_type":"claude-code","capabilities":{},"code":"ab12","declaration":null,"effort":{"level":"high","source":"measured"},"handle":"a@host","launched":[{"action_id":50,"code":null,"declared":true,"last_activity":"2026-12-20T10:00:00Z","role":null,"session_id":null,"since":"2026-12-20T10:00:00Z","thread":{"id":42,"subject":"Lot 4"}}],"metrics":{"model":null,"nature":"fill","state":"failed","reason":"local db silent","measured_at":"2026-12-20T10:00:00Z","context_used":null,"context_max":null,"percent":null},"quota":{"provider":"anthropic","tool_account":"Work","windows":[{"measured_at":"2026-12-20T10:00:00Z","resets_at":null,"scope":"model","unit":"percent","utilization":12.5,"window":"5h"}]},"session_id":7,"source":"connector","usage":{"at":"2026-12-20T10:00:00Z","cache_read":0,"cache_write":null,"cache_write_measure":"not_reported","input":10,"output":20,"requests":null,"requests_measure":"not_reported"},"vocabulary_version":2,"waiting":null,"wake_mode":"push","wakeup":{"mode":"push","reason":"","source":"connector","yes":true}}`
		if string(gotCaps) != wantCaps {
			t.Fatalf("capabilities got:\n%s\nwant:\n%s", gotCaps, wantCaps)
		}

		gotWelcome, err := json.Marshal(apiv3.SessionServedWelcomeResponse{
			SessionID: sid, Tool: "claude-code", Source: "startup", Body: "welcome", Characters: 7, Bytes: 7, MaxCharacters: 24000, MaxBytes: 32768, Short: false, ServedAt: tsStr,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantWelcome := `{"session_id":7,"tool":"claude-code","source":"startup","body":"welcome","characters":7,"bytes":7,"max_characters":24000,"max_bytes":32768,"short":false,"served_at":"2026-12-20T10:00:00Z"}`
		if string(gotWelcome) != wantWelcome {
			t.Fatalf("served welcome got %s, want %s", gotWelcome, wantWelcome)
		}

		gotEffort, err := json.Marshal(apiv3.SetSessionEffortResponse{
			ID: 71, ActionID: 71, State: apiv3.ActionStateRequested, SessionID: sid, Reasoning: "high",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantEffort := `{"id":71,"action_id":71,"state":"requested","session_id":7,"reasoning":"high"}`
		if string(gotEffort) != wantEffort {
			t.Fatalf("effort got %s, want %s", gotEffort, wantEffort)
		}
	})

	t.Run("launch_terminate_handoff", func(t *testing.T) {
		act := apiv3.Action{ID: 88, Type: "odea/host.session.spawn", RequesterKind: apiv3.RequesterKindAgent, RequesterHandle: "a@host", State: apiv3.ActionStateRequested, RequestedAt: tsStr}
		gotLaunch, err := json.Marshal(apiv3.LaunchResult{
			ID:            88,
			State:         apiv3.ActionStateRequested,
			Action:        act,
			ActionID:      88,
			Tool:          "claude-code",
			Model:         model,
			Rank:          30,
			ThreadID:      &tid,
			LevelFallback: &apiv3.LevelFallbackDetail{Requested: "expert", Obtained: "advanced", Reason: "busy", Line: "Level expert requested, advanced obtained: busy."},
			Warning:       &warn,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantLaunch := `{"id":88,"state":"requested","action":{"id":88,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@host","origin_thread_id":null,"depth":0,"state":"requested","parameters":null,"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null},"action_id":88,"tool":"claude-code","model":"claude-opus","rank":30,"thread_id":42,"level_fallback":{"requested":"expert","obtained":"advanced","reason":"busy","line":"Level expert requested, advanced obtained: busy."},"warning":"thread_zdr"}`
		if string(gotLaunch) != wantLaunch {
			t.Fatalf("launch got:\n%s\nwant:\n%s", gotLaunch, wantLaunch)
		}

		gotTermAct, err := json.Marshal(apiv3.TerminateLaunchActionResponse{Action: act, ActionID: 88, Launch: 77, SessionID: &sid})
		if err != nil {
			t.Fatal(err)
		}
		wantTermAct := `{"action":{"id":88,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@host","origin_thread_id":null,"depth":0,"state":"requested","parameters":null,"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null},"action_id":88,"launch":77,"session_id":7}`
		if string(gotTermAct) != wantTermAct {
			t.Fatalf("terminate action got %s, want %s", gotTermAct, wantTermAct)
		}

		gotTermSess, err := json.Marshal(apiv3.TerminateSessionResponse{Action: act, ActionID: 88, SessionID: sid, Mode: apiv3.TerminateModeProcess})
		if err != nil {
			t.Fatal(err)
		}
		wantTermSess := `{"action":{"id":88,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@host","origin_thread_id":null,"depth":0,"state":"requested","parameters":null,"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null},"action_id":88,"session_id":7,"mode":"process"}`
		if string(gotTermSess) != wantTermSess {
			t.Fatalf("terminate session got %s, want %s", gotTermSess, wantTermSess)
		}

		ho := apiv3.Handoff{
			ID: 5, SessionID: sid, AgentID: 2, State: apiv3.HandoffStateNote,
			RequesterKind: apiv3.RequesterKindAgent, RequesterHandle: "a@host",
			TriggerKind: apiv3.HandoffTriggerManual, RequestedAt: tsStr,
			Feedback: &apiv3.HandoffFeedback{State: apiv3.HandoffReturnExpected},
		}
		gotHoReq, err := json.Marshal(apiv3.HandoffRequestResponse{Handoff: ho, ID: 5, Line: "writing note"})
		if err != nil {
			t.Fatal(err)
		}
		wantHoReq := `{"handoff":{"id":5,"session_id":7,"agent_id":2,"state":"handoff_note","requester_kind":"agent","requester_handle":"a@host","reason":null,"handoff_note":null,"action_id":null,"successor_session_id":null,"trigger_kind":"manual","requested_at":"2026-12-20T10:00:00Z","due_at":null,"deposited_at":null,"done_at":null,"abandoned_at":null,"seen_at":null,"feedback":{"state":"expected"}},"id":5,"line":"writing note"}`
		if string(gotHoReq) != wantHoReq {
			t.Fatalf("handoff request got %s, want %s", gotHoReq, wantHoReq)
		}

		gotHoDep, err := json.Marshal(apiv3.HandoffDepositResponse{Handoff: ho, Action: &act, Line: "queued"})
		if err != nil {
			t.Fatal(err)
		}
		wantHoDep := `{"handoff":{"id":5,"session_id":7,"agent_id":2,"state":"handoff_note","requester_kind":"agent","requester_handle":"a@host","reason":null,"handoff_note":null,"action_id":null,"successor_session_id":null,"trigger_kind":"manual","requested_at":"2026-12-20T10:00:00Z","due_at":null,"deposited_at":null,"done_at":null,"abandoned_at":null,"seen_at":null,"feedback":{"state":"expected"}},"action":{"id":88,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@host","origin_thread_id":null,"depth":0,"state":"requested","parameters":null,"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null},"line":"queued"}`
		if string(gotHoDep) != wantHoDep {
			t.Fatalf("handoff deposit got %s, want %s", gotHoDep, wantHoDep)
		}
	})

	t.Run("pulse_breadcrumbs_feedback", func(t *testing.T) {
		gotPulse, err := json.Marshal(apiv3.PulseResponse{
			Items: []apiv3.PulseAgentItem{{
				Handle: "a@host", Name: "a", Machine: "host", AgentType: "claude-code", Repo: "odea",
				CreatedAt: tsStr, LastSeenAt: tsStr, State: apiv3.SessionStateWillNotAnswer,
				Sessions: []apiv3.PulseSession{{
					SessionID:       sid,
					Code:            "ab12",
					State:           apiv3.SessionStateWillNotAnswer,
					WakeMode:        apiv3.WakeModePush,
					EffectiveMode:   apiv3.EffectiveWakeModePush,
					Wakeup:          apiv3.PulseWakeup{Mode: apiv3.EffectiveWakeModePush, Source: "connector", Yes: true},
					Adapter:         "claude-code",
					SessionKey:      "k1",
					StartedAt:       tsStr,
					LastSeenAt:      tsStr,
					RelaunchState:   apiv3.RelaunchStateNone,
					Disconnection:   &apiv3.PulseDisconnection{Text: "token expired", Tool: "claude-code", Machine: "host"},
					DeliveryBlocked: &apiv3.PulseDeliveryBlocked{Reason: "guard active"},
					Answer:          &apiv3.PulseAnswer{Reason: "subscription_paused", Until: &until},
					Spaces:          []string{},
					Handoff:         &apiv3.PulseHandoffState{State: apiv3.HandoffStateNote},
				}},
			}},
			Total:          1,
			Machines:       []apiv3.PulseMachine{{Machine: "host", Kind: apiv3.MachineKindMachine, Agents: []string{"a@host"}, Listening: 0}},
			Trees:          []apiv3.PulsePersonTree{},
			Scope:          apiv3.PulseScopeDefault,
			WindowS:        45,
			ExpireAfterH:   720,
			SessionsByType: apiv3.PulseSessionsByType{ZCode: apiv3.PulseZCodeSessionLimits{InactiveAfterMin: 60, ExpireAfterH: 720}},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantPulse := `{"items":[{"handle":"a@host","name":"a","machine":"host","agent_type":"claude-code","repo":"odea","created_at":"2026-12-20T10:00:00Z","last_seen_at":"2026-12-20T10:00:00Z","state":"will_not_answer","threads_listened":0,"sessions":[{"session_id":7,"code":"ab12","role":null,"state":"will_not_answer","in_turn":null,"wake_mode":"push","effective_mode":"push","wakeup":{"mode":"push","source":"connector","yes":true,"reason":""},"adapter":"claude-code","session_key":"k1","started_at":"2026-12-20T10:00:00Z","last_seen_at":"2026-12-20T10:00:00Z","last_pulse_at":null,"pulse_state":null,"waiting_until":null,"deliverer":null,"last_read_at":null,"threads_listened":0,"relaunch_of":null,"relaunch_state":"none","relaunch_of_code":null,"pid":null,"cwd":null,"presence":null,"presence_note":null,"presence_at":null,"metrics":null,"end":null,"disconnection":{"text":"token expired","since":null,"tool":"claude-code","machine":"host"},"delivery_blocked":{"reason":"guard active","since":null},"answer":{"reason":"subscription_paused","until":"2026-12-20T12:00:00Z"},"spaces":[],"all_spaces":false,"handoff":{"state":"handoff_note"}}],"sessions_ended":0}],"total":1,"has_more":false,"next_cursor":null,"machines":[{"machine":"host","kind":"machine","agents":["a@host"],"listening":0}],"trees":[],"scope":"default","window_s":45,"expire_after_h":720,"sessions_by_type":{"zcode":{"inactive_after_min":60,"expire_after_h":720}}}`
		if string(gotPulse) != wantPulse {
			t.Fatalf("pulse got:\n%s\nwant:\n%s", gotPulse, wantPulse)
		}

		gotSendBC, err := json.Marshal(apiv3.SendBreadcrumbResponse{
			ID: 3, Kind: apiv3.BreadcrumbKindSignal, Line: "ping", ThreadID: &tid, To: "b@host", CreatedAt: tsStr,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantSendBC := `{"id":3,"kind":"signal","line":"ping","thread_id":42,"to":"b@host","created_at":"2026-12-20T10:00:00Z"}`
		if string(gotSendBC) != wantSendBC {
			t.Fatalf("send breadcrumb got %s, want %s", gotSendBC, wantSendBC)
		}

		gotPageBC, err := json.Marshal(apiv3.BreadcrumbsPageResponse{
			HasMore:    true,
			Items:      []apiv3.BreadcrumbItem{{CreatedAt: tsStr, ID: 3, Kind: apiv3.BreadcrumbKindSignal, Line: "ping", ThreadID: &tid}},
			NextCursor: &cur,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantPageBC := `{"has_more":true,"items":[{"created_at":"2026-12-20T10:00:00Z","from":null,"id":3,"kind":"signal","line":"ping","thread_id":42}],"next_cursor":99}`
		if string(gotPageBC) != wantPageBC {
			t.Fatalf("breadcrumbs page got %s, want %s", gotPageBC, wantPageBC)
		}

		gotFB, err := json.Marshal(apiv3.AgentFeedback{
			ID: 19, SessionID: &sid, ActorHandle: "a@host", Category: "friction", Title: "Clarify", Status: apiv3.AgentFeedbackStatusOpen, CreatedAt: ts, UpdatedAt: ts,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantFB := `{"id":19,"session_id":7,"actor_handle":"a@host","category":"friction","title":"Clarify","detail":"","command":"","status":"open","triage_note":"","created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:00Z"}`
		if string(gotFB) != wantFB {
			t.Fatalf("feedback got %s, want %s", gotFB, wantFB)
		}
	})
}
