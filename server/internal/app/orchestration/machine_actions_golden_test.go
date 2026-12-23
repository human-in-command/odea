package orchestration

import (
	"context"
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

// The golden bytes of the parameters of machine actions, fixed on what was
// written before they shared one struct per type with the connector (#1785).

func TestLaunchActionParamsGolden(t *testing.T) {
	account := int64(7)
	brief := int64(31)
	full := launchCreationInput{
		actor: domain.Actor{Kind: domain.ActorSession},
		in: LaunchSessionInput{Level: " expert ", Role: " Builder ", Because: "why", Starter: true,
			Isolation: "worktree", AvailabilityID: func() *int64 { v := int64(9); return &v }()},
		mach:             domain.Machine{ID: 10, Name: "devbox"},
		sel:              launchSelection{LaunchTarget: domain.LaunchTarget{Tool: "claude-code", Model: "claude-sonnet-5-5", Provider: "anthropic", AccountID: &account}, effort: "high"},
		rank:             20,
		levelFallback:    &domain.LevelFallback{Requested: "max", Obtained: "expert", Reason: "no credit"},
		warning:          "careful",
		resolvedRepo:     "odea",
		resolvedCWD:      "/srv/odea",
		threadID:         77,
		inTeamThread:     true,
		originThreadID:   101,
		approvedBy:       4,
		newThreadSubject: "subject",
		taskContract:     &domain.TaskContract{OutputSchema: domain.OutputSchema{Type: "object", Required: []string{"a"}}},
		ownerAccounts:    []domain.ToolAccount{{ID: 7, Provider: "anthropic", Label: "Claude", Key: "key", Type: domain.AccountTypeSubscription}},
	}
	bare := launchCreationInput{sel: launchSelection{LaunchTarget: domain.LaunchTarget{Tool: "claude-code"}}}
	for _, c := range []struct {
		name, brief, instruction string
		briefID                  *int64
		docs                     []domain.AttachedDocSummary
		in                       launchCreationInput
		want                     string
	}{
		{"full", "do", "go", &brief, []domain.AttachedDocSummary{{ID: 3, Title: "plan", AccessMode: domain.DeckAccessModeRead}}, full,
			`{"account_key":"key","account_label":"Claude","account_type":"subscription","approved_by":4,"attached_docs":[{"id":3,"title":"plan","access_mode":"read"}],"availability_id":9,"because":"why","brief":"do","brief_message_id":31,"choice":"requester","cwd":"/srv/odea","folder":"/srv/odea","instruction":"go","isolation":"worktree","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-sonnet-5-5","name":"Builder","origin_thread_id":101,"provider":"anthropic","rank":20,"reasoning":"high","repo":"odea","repository":"odea","role":"Builder","starter":true,"task_contract":{"output_schema":{"type":"object","required":["a"]}},"team_thread":true,"thread_id":77,"thread_subject":"subject","tool":"claude-code","tool_account_id":7,"warning":"careful"}`},
		{"empty values stay written", "", "", nil, nil, bare,
			`{"brief":"","choice":"odea","cwd":"","folder":"","instruction":"","level":"","machine":"","machine_id":0,"model":"","name":"claude-code","rank":0,"repo":"","repository":"","role":"","tool":"claude-code"}`},
	} {
		got, err := buildLaunchActionParams(c.in, c.brief, c.instruction, c.briefID, c.docs)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}

// A handoff stored by 1.1.0 and launched by this server gives the same launch.
func TestStoredHandoffOf110Golden(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.repo.handoffs[h.sess.ID] = domain.Handoff{ID: 7, SessionID: h.sess.ID, AgentID: h.sess.AgentID, State: domain.HandoffStateNote,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Reason: "relay", TriggerKind: domain.HandoffTriggerManual,
		Parameters: []byte(`{"tool": "claude-code", "depth": 1, "level": "expert", "model": "claude-opus-5-5", "choice": "odea", "confirm": true, "provider": "anthropic", "isolation": "", "reasoning": "high", "thread_id": 77, "approved_by": 4, "tool_changed": false, "level_fallback": {"reason": "no credit", "obtained": "expert", "requested": "max"}, "tool_account_id": 10}`)}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if _, _, err := h.svc.DepositHandoffNote(h.ctx, owner, h.sess.ID, "Do this."); err != nil {
		t.Fatalf("DepositHandoffNote: %v", err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","approved_by":4,"brief":"Do this.","choice":"odea","cwd":"","folder":"","handoff_id":7,"handoff_note_len":8,"instruction":"…","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-opus-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}

// A chain retry starting from a successor launch keeps every value of it. The
// column is jsonb, which keeps no key order: the comparison is on sorted keys.
func TestChainRetryFromSuccessorLaunchGolden(t *testing.T) {
	params := `{"account_key":"sk-old","account_label":"GLM old","account_type":"subscription","approved_by":4,"brief":"","choice":"odea","cwd":"","fallback_credit":true,"folder":"","handoff_id":900,"handoff_note_len":0,"instruction":"resume","isolation":"worktree","level":"standard","level_fallback":{"requested":"max","obtained":"expert","reason":""},"machine":"workstation","machine_id":10,"model":"claude-sonnet-5-5","name":"Builder","original_brief":"first","original_role":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"xai","reasoning":"high","refusals":[{"provider":"openrouter","cause":""}],"repo":"","repository":"","role":"Builder","thread_id":101,"tool":"claude-code","tool_account_id":7,"tried":[{"account":99,"model":"old"}]}`
	svc, repo, _ := chainEnv(t, params)
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	in := TurnFailureInput{SessionKey: "key", Cause: "quota exhausted", Kind: "quota", FirstTurn: true}
	if _, err := svc.ReportTurnFailure(context.Background(), conn, in); err != nil {
		t.Fatalf("ReportTurnFailure: %v", err)
	}
	next := chainSpawnOf(repo)
	if next == nil {
		t.Fatal("no retry")
	}
	var v any
	if err := json.Unmarshal(next.Parameters, &v); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	assertGolden(t, string(got), `{"account_type":"subscription","approved_by":4,"brief":"","choice":"odea","cwd":"","fallback_credit":true,"folder":"","handoff_id":900,"handoff_note_len":0,"instruction":"resume","isolation":"worktree","level":"standard","level_fallback":{"obtained":"expert","reason":"","requested":"max"},"machine":"workstation","machine_id":10,"model":"gemini-4-neon-medium","name":"Builder","original_brief":"first","original_role":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"google","refusals":[{"cause":"","provider":"openrouter"},{"cause":"quota exhausted","provider":"anthropic"}],"repo":"","repository":"","role":"Builder","thread_id":101,"tool":"gemini","tool_account_id":8,"tried":[{"account":99,"model":"old"},{"account":7}]}`)
}
