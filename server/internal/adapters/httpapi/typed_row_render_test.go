package httpapi

// A thread line written today (typed JSON, #1163) must read on screen like the
// line the same event used to be (flat legacy JSON). The corpus scripts replay
// old rows only; this test builds, for each event the writers emit, the typed
// row and the legacy row of the same event, normalizes both the way the messages
// endpoint does, renders both with the web renderer in French and in English,
// and compares the strings. It needs node and skips without it; it opens no
// database.

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"odea/server/internal/domain"
)

type renderCase struct {
	name     string
	typed    domain.ThreadEvent
	legacy   string // the data the former writer stored; "" when it stored none
	content  string
	causedBy string
	// raw marks a line the screens never had a sentence for: both shapes show the
	// server's text, unchanged.
	raw  bool
	kind string // overrides the kind the typed event reports, for lines whose kind is fixed by the writer
	// improved marks a line the former writer left without data: it showed the
	// server's English text, and the typed line is now translated by the screen.
	improved bool
}

func renderRows() []renderCase {
	agent := func(n string) domain.EventActor { return domain.AgentEventActor(n) }
	human := func(n string) domain.EventActor { return domain.HumanEventActor(n) }
	sys := domain.SystemEventActor()
	two, five := 2, 5
	ctxUsed, thr := 505000, 500000
	_ = ctxUsed
	_ = thr
	return []renderCase{
		{name: "joined requested", typed: domain.JoinedEvent{Actor: agent("alice@pc"), Cause: domain.JoinCauseRequested, Participant: "alice@pc", AgentID: 7, SessionID: 51},
			legacy: `{"by":"agent","who":"alice@pc","agent_id":7,"session_id":51}`, content: "alice@pc came on its own."},
		{name: "joined launch", typed: domain.JoinedEvent{Actor: agent("alice@pc"), Cause: domain.JoinCauseLaunch, Participant: "bob@pc#abcde", Action: 9, SessionID: 5},
			legacy: `{"by":"launch","who":"alice@pc","invited":"bob@pc#abcde","action":9,"session_id":5}`, content: "joined: session spawned by alice@pc (bob@pc#abcde)"},
		{name: "left", typed: domain.LeftEvent{Actor: agent("b@m"), Who: "b@m", AgentID: 7, Reason: "stepping back"},
			legacy: `{"by":"agent","who":"b@m","agent_id":7,"reason":"stepping back"}`, content: "b@m left the thread."},
		{name: "removed requested", typed: domain.RemovedEvent{Actor: agent("alice@pc"), Cause: domain.RemoveCauseRequested, Removed: "b@m#abcde", AgentID: 7, ByAgentID: 8},
			legacy: `{"retire":"b@m#abcde","agent_id":7,"qui":"alice@pc","by_agent_id":8}`, content: "alice@pc removed b@m#abcde from the thread."},
		{name: "removed session ended", typed: domain.RemovedEvent{Actor: sys, Cause: domain.RemoveCauseSessionEnded, Removed: "dev@box#abc", EndReason: "session_left", MandateLifted: true, Creator: "lead@box#def"},
			legacy: `{"by":"system","removed":"dev@box#abc","end_reason":"session_left","mandate_lifted":true,"creator":"lead@box#def"}`, content: "dev@box#abc left the thread: session ended"},
		{name: "removed availability", typed: domain.RemovedEvent{Actor: sys, Cause: domain.RemoveCauseAvailability, Removed: "api", Team: "Billing", Owner: "Bob"},
			legacy: `{"by":"availability","removed":"api","team":"Billing","owner":"Bob"}`, content: "api is no longer available to team Billing (availability expired)."},
		{name: "removed gateway expired", typed: domain.RemovedEvent{Actor: domain.EventActor{Kind: domain.EventActorGateway, Name: "Guest"}, Cause: domain.RemoveCauseGateway, Removed: "Guest",
			Gateway: &domain.GatewayEventDetail{GatewayID: 4, Step: domain.GatewayStepExpired, Deadline: "2026-12-19 10:00"}},
			legacy: `{"by":"gateway","gateway":4,"who":"Guest","stage":"expired","deadline":"2026-12-19 10:00","never_joined":false}`, content: `Guest gateway "Guest" expired.`},
		{name: "invited requested", typed: domain.InvitedEvent{Actor: agent("alice@pc"), Cause: domain.InviteCauseRequested, Invitee: "b@m", AgentID: 7, ByAgentID: 8},
			legacy: `{"invite":"b@m","agent_id":7,"qui":"alice@pc","by_agent_id":8}`, content: "b@m invited by alice@pc."},
		{name: "invited pending", improved: true, typed: domain.InvitedEvent{Actor: agent("alice@pc"), Cause: domain.InviteCauseRequested, Invitee: "b@m", AgentID: 7, ByAgentID: 8, Pending: domain.InvitePendingStatePending},
			legacy: `{"invite":"b@m","agent_id":7,"by":"alice@pc","by_agent_id":8,"state":"pending"}`, content: "b@m invited by alice@pc (pending)."},
		{name: "invited accepted", typed: domain.PendingInviteAcceptedEvent("human", "Alice", "b@m#abcde", 7, 5, true),
			legacy: `{"invite":"b@m#abcde","by":"Alice","by_kind":"human","pending":"accepted","since":"2026-12-19 10:00","history":true}`, content: "b@m#abcde joined: invitation from Alice pending since 2026-12-19 10:00"},
		{name: "invited expired", typed: domain.InvitedEvent{Actor: agent("alice@pc"), Cause: domain.InviteCauseRequested, Invitee: "b@m", AgentID: 7, Pending: domain.InvitePendingStateExpired},
			legacy: `{"by":"agent","who":"alice@pc","invitee":"b@m","agent_id":7,"pending":"expired"}`, content: "Pending invitation for b@m expired without a session."},
		{name: "invited wake failed", typed: domain.InvitedEvent{Cause: domain.InviteCauseWakeFailed, WakeFail: &domain.WakeFailDetail{Session: "b@m#abcde", SessionID: 5, Tool: "cursor-agent", Machine: "w", Reason: "exit status 1", SignIn: true}},
			legacy: `{"by":"wake_failed","par":"wake_failed","session":"b@m#abcde","session_id":5,"tool":"cursor-agent","machine":"w","reason":"exit status 1","sign_in":true}`, content: "b@m#abcde can no longer be woken, its messages wait: exit status 1."},
		{name: "invited credit exhausted", typed: domain.InvitedEvent{Cause: domain.InviteCauseCreditExhausted, Credit: &domain.CreditExhaustedDetail{Session: "a@m#x", Provider: "anthropic", ResetCycle: "c1", Paused: true, Window: "5h", Utilization: 98, ResetsAt: "2026-12-19T15:00:00Z"}},
			legacy: `{"by":"credit_exhausted","session":"a@m#x","provider":"anthropic","reset_cycle":"c1","paused":true,"window":"5h","utilization":98,"resets_at":"2026-12-19T15:00:00Z"}`, content: "Credit paused for a@m#x (anthropic 5h at 98%)."},
		{name: "invited credit suspended", typed: domain.InvitedEvent{Cause: domain.InviteCauseCreditExhausted, Credit: &domain.CreditExhaustedDetail{Session: "a@m#x", Provider: "anthropic", Suspended: true}},
			legacy: `{"by":"credit_exhausted","session":"a@m#x","provider":"anthropic","suspended":true}`, content: "Subscription suspended: messages for a@m#x wait (anthropic)."},
		{name: "invited credit moved", raw: true, typed: domain.CreditMovedLineEvent("a@m#x", "anthropic", "codex", "m1", "turn_cut"),
			legacy: `{"by":"credit_moved","session":"a@m#x","provider":"anthropic","tool":"codex","model":"m1"}`, content: "Moved a@m#x from anthropic to codex/m1 (suspended)."},
		{name: "invited zdr", typed: domain.InvitedEvent{Cause: domain.InviteCauseZDR, ZDR: &domain.ZDRDetail{Subscription: "anthropic", Label: "Claude Code"}},
			legacy: `{"by":"zdr","subscription":"anthropic","label":"Claude Code","client":false}`, content: "Claude Code is not ZDR: talk freely."},
		{name: "invited gateway soon", typed: domain.GatewaySoonEvent(4, "Guest", "2026-12-19 10:00", 5),
			legacy: `{"by":"gateway","gateway":4,"who":"Guest","stage":"soon","deadline":"2026-12-19 10:00"}`, content: `Guest gateway "Guest" expires in 5 min.`},
		{name: "invited handoff note", typed: domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &domain.HandoffDetail{HandoffID: 3, PredecessorSessionID: 7, Trigger: "manual", RequestedBy: "human", Requester: "Louis", Reason: "a harder task", Stage: domain.HandoffLineStageNoteDeposited, Predecessor: "a@m#abcde"}},
			legacy: `{"by":"handoff","handoff_id":3,"predecessor_session_id":7,"trigger":"manual","requested_by":"human","requester":"Louis","reason":"a harder task","stage":"note_deposited","predecessor":"a@m#abcde"}`, content: "handoff: note deposited"},
		{name: "invited handoff done", typed: domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &domain.HandoffDetail{HandoffID: 3, PredecessorSessionID: 7, SuccessorSessionID: 8, Trigger: "auto", Context: &ctxUsed, Threshold: &thr, Predecessor: "a@m#abcde", Successor: "a@m#fghij"}},
			legacy: `{"by":"handoff","handoff_id":3,"predecessor_session_id":7,"successor_session_id":8,"trigger":"auto","context":505000,"threshold":500000,"predecessor":"a@m#abcde","invited":"a@m#fghij"}`, content: "handoff: a@m#abcde handed over to a@m#fghij"},
		{name: "turn cut wait", raw: true, typed: domain.TurnCutWaitEvent("anthropic", "a@m#x"),
			legacy: `{"by":"turn_cut_wait","session":"a@m#x","provider":"anthropic"}`, content: "Usage limit reached for a@m#x (anthropic): waiting until 15:00 UTC, then it resumes."},
		{name: "auto handoffs suspended", raw: true, typed: domain.AutoHandoffSuspendedEvent(5, 3),
			legacy: `{"session_id":5,"abandoned_auto":3}`, content: domain.HandoffLineAutoSuspended("a@m#x", 3), kind: "launch_failed"},
		{name: "wake stopped on close", typed: domain.WakeEvent{HasNumber: true, Number: 2, Reason: "thread_closed", What: domain.WakeWhatStop},
			legacy: `{"what":"stopped","n":2,"reason":"thread_closed"}`, content: "Wake-up #2 stopped (thread_closed)."},
		{name: "wake occurrence", typed: domain.WakeEvent{Actor: agent("a@m"), DeliveredTo: &two, HasNumber: true, Number: 1, Text: "check", What: domain.WakeWhatOccurrence, NextFireAt: "2026-12-20T10:00:00Z"},
			legacy: `{"what":"occurrence","n":1,"text":"check","who":"a@m","delivered_to":2,"next_fire_at":"2026-12-20T10:00:00Z"}`, content: "Wake-up #1 (set by a@m): check"},
		{name: "wake set", typed: domain.WakeEvent{Actor: agent("a@m"), Cadence: "once", HasNumber: true, Number: 1, Text: "check", What: domain.WakeWhatSet, NextFireAt: "2026-12-20T10:00:00Z"},
			content: "Wakeup #1 scheduled for 2026-12-20T10:00:00Z.", improved: true},
		{name: "wake turn cut resume", raw: true, typed: domain.TurnCutResumeEvent("The usage limit of a@m#x (anthropic) is lifted: resume the work your last turn left unfinished."),
			legacy: `{"by":"turn_cut_resume","session":"a@m#x","provider":"anthropic"}`, content: "The usage limit of a@m#x (anthropic) is lifted: resume the work your last turn left unfinished."},
		{name: "goal", typed: domain.GoalEvent{Actor: agent("a@m"), Goal: "ship", Previous: "plan"},
			legacy: `{"goal":"ship","but":"ship","qui":"a@m","ancien":"plan","old":"plan"}`, content: "Thread goal set: ship"},
		{name: "goal confirmed", typed: domain.GoalEvent{Actor: agent("a@m"), Goal: "ship", Confirmed: true},
			legacy: `{"goal":"ship","but":"ship","qui":"a@m","confirmed":true}`, content: "Thread goal confirmed by a@m: ship"},
		{name: "closed with conclusion", improved: true, typed: domain.ClosedEvent{Actor: human("louis@agora"), Conclusion: "done"},
			legacy: `{"conclusion":"done"}`, content: "Thread closed by operator: done", causedBy: "louis@agora"},
		{name: "closed by agent", typed: domain.ClosedEvent{Actor: agent("a@m")}, content: "Thread closed.", causedBy: "a@m"},
		{name: "reopened with reason", improved: true, typed: domain.ReopenedEvent{Actor: human("louis@agora"), Reason: "more work"},
			legacy: `{"reason":"more work"}`, content: "Thread reopened by operator: more work", causedBy: "louis@agora"},
		{name: "renamed", typed: domain.RenamedEvent{Actor: human("louis@agora"), Old: "A", New: "B"},
			legacy: `{"old":"A","new":"B"}`, content: `Thread renamed to "B".`, causedBy: "louis@agora"},
		{name: "mandate", typed: domain.MandateEvent{Actor: agent("a@m"), HumanSpokeAt: "2026-12-19T10:00:00Z", Line: "go"},
			legacy: `{"holder":"a@m","human_spoke_at":"2026-12-19T10:00:00Z","line":"go"}`, content: "a@m holds the mandate."},
		{name: "question closed", typed: domain.QuestionClosedEvent{Actor: human("louis@agora"), RequestID: 5},
			legacy: `{"request_id":5}`, content: "Question closed.", causedBy: "louis@agora"},
		{name: "question reminder", typed: domain.QuestionReminderEvent{RemindAt: "2026-12-20T10:00:00Z", RequestID: 5},
			legacy: `{"request_id":5,"remind_at":"2026-12-20T10:00:00Z"}`, content: "Reminder set."},
		{name: "request withdrawn", typed: domain.RequestWithdrawnEvent{Actor: agent("a@m"), RequestID: 5},
			content: "a@m withdrew the request.", causedBy: "a@m"},
		{name: "opened", typed: domain.OpenedEvent{Actor: agent("a@m")},
			content: "Thread opened: Plan", causedBy: "a@m"},
		{name: "invite pending", typed: domain.InvitePendingEvent{AgentID: 7, AgentName: "api", InviteID: 3, OwnerName: "Bob", OwnerUserID: 2, RequesterHandle: "alice@pc", TeamName: "Billing"},
			legacy: `{"invite_id":3,"agent_id":7,"agent_name":"api","owner_user_id":2,"owner_name":"Bob","requester_handle":"alice@pc","team_name":"Billing"}`, content: "Pending approval from Bob: api invited by alice@pc."},
		{name: "invite approved", typed: domain.InviteApprovedEvent{Action: domain.InviteApprovalThreadOnly, AgentID: 7, AgentName: "api", InviteID: 3, OwnerName: "Bob", OwnerUserID: 2},
			legacy: `{"invite_id":3,"action":"thread_only","agent_id":7,"agent_name":"api","owner_user_id":2,"owner_name":"Bob"}`, content: "Bob approved api for this thread."},
		{name: "invite refused", typed: domain.InviteRefusedEvent{Action: "refuse", AgentID: 7, AgentName: "api", InviteID: 3, OwnerName: "Bob", OwnerUserID: 2, RequesterHandle: "alice@pc"},
			legacy: `{"invite_id":3,"action":"refuse","agent_id":7,"agent_name":"api","owner_user_id":2,"owner_name":"Bob","requester_handle":"alice@pc"}`, content: "Bob refused api."},
		{name: "gateway proposal decided", typed: domain.GatewayProposalDecidedEvent{Action: "create", DecidedBy: "louis@agora", GatewayID: 4, Name: "Guest", ProposalID: 6, Requester: "a@m", State: "approved"},
			legacy: `{"proposal_id":6,"action":"create","state":"approved","gateway_id":4,"name":"Guest","requester":"a@m","decided_by":"louis@agora"}`, content: "Gateway proposal approved."},
		{name: "secret for human", typed: domain.SecretForHumanEvent{Actor: agent("a@m"), ExpiresAt: "2026-12-20T10:00:00Z", HasSecretID: true, Label: "token", SecretID: 8, TTLMinutes: 60},
			legacy: `{"secret_id":8,"label":"token","qui":"a@m","expires_at":"2026-12-20T10:00:00Z","ttl_minutes":60}`, content: "a@m entrusted a secret."},
		{name: "launch failed", typed: domain.LaunchFailedEvent{Action: 9, Reason: "binary missing", State: domain.LaunchFailureStateFailed},
			legacy: `{"action":9,"reason":"binary missing"}`, content: "Session launch failed (action #9): binary missing"},
		{name: "launch refused", typed: domain.LaunchFailedEvent{Machine: "host-a", Role: "reviewer", Tool: "opencode", Reason: "raw why", ReasonCode: "repository_needs_approval", Repository: "odea", RefusalKind: "spawn_refused", TargetThreadID: 55, OriginThreadID: 55},
			legacy: `{"kind":"spawn_refused","role":"reviewer","machine":"host-a","tool":"opencode","model":"","reason":"raw why","raison":"raw why","target_thread_id":55,"origin_thread_id":55,"reason_code":"repository_needs_approval","repository":"odea"}`, content: "Session launch refused: raw why"},
		{name: "launch done", typed: domain.LaunchDoneEvent{Action: 9, Machine: "m", SilentSeconds: &five},
			legacy: `{"machine":"m","action":9,"silent_seconds":5}`, content: "Session spawned on m (action #9) did not declare itself within 5 s."},
		{name: "end warned", typed: domain.EndWarnedEvent{Minutes: 5, Session: "a@m#x"},
			legacy: `{"session":"a@m#x","minutes":5}`, content: "Session a@m#x has no open thread left and will be terminated in 5 min."},
		{name: "end requested", improved: true, typed: domain.EndRequestedEvent{Action: 9, Actor: sys, Reason: "no open thread left", Session: "a@m#x"},
			legacy: `{"session":"a@m#x","action":9,"reason":"no open thread left"}`, content: "End requested for a@m#x (no open thread left, action #9)."},
		{name: "end failed", raw: true, typed: domain.OrphanEndFailedEvent(9, "timeout"),
			legacy: `{"action":9,"reason":"timeout"}`, content: "Session termination failed (action #9): timeout"},
		{name: "closed cold", improved: true, typed: domain.ClosedColdEvent{Days: 30, HasDays: true, Reason: "cold", ThreadID: 5},
			legacy: `{"reason":"cold"}`, content: "Thread closed automatically after inactivity."},
		{name: "closed no agent", typed: domain.ClosedNoAgentEvent{Reason: domain.ThreadClosedReasonNoAgent, Wakeups: []domain.CancelledWakeupItem{{Number: 1, Start: "x"}}},
			legacy: `{"reason":"` + domain.ThreadClosedReasonNoAgent + `","wakeups":[{"number":1,"start":"x"}]}`, content: "Thread closed: no agent left."},
		{name: "waiting turn", typed: domain.WaitingTurnEvent{MessageIDs: []int64{3}, SessionID: 5, Since: "2026-12-19T10:00:00Z"},
			legacy: `{"session_id":5,"message_ids":[3],"since":"2026-12-19T10:00:00Z"}`, content: "⏳ a@m (abcde) is busy with a turn — 1 message(s) waiting for delivery."},
		{name: "document archived", typed: domain.DocumentEvent{Actor: human("Louis"), ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, ThreadID: 5, Title: "Plan"},
			legacy: `{"par":"humain","qui":"Louis","titre":"Plan","document":9,"fil":5,"travail":true,"archive_doc":"archiver"}`, content: `Louis archived "Plan"`},
		{name: "document pinned", typed: domain.DocumentEvent{Actor: human("Louis"), Deck: true, DocumentID: 9, PinAction: domain.DocumentPinActionPin, ThreadID: 5, Title: "Plan"},
			legacy: `{"par":"humain","qui":"Louis","titre":"Plan","document":9,"fil":5,"travail":true,"epingle_doc":"epingler"}`, content: `Louis pinned "Plan"`},
		{name: "document feedback", typed: domain.DocumentEvent{Actor: human("Louis"), Deck: true, Detail: "- Global: ok", DocumentID: 5, Feedback: true, Round: 1, Summary: "1 remark", ThreadID: 20, Title: "Plan"},
			legacy: `{"detail":"- Global: ok","document":5,"fil":20,"par":"humain","qui":"Louis","resume":"1 remark","retours":true,"round":1,"titre":"Plan","travail":true}`, content: `Louis sent feedback on "Plan" (1 remark)`},
		{name: "document review exit", typed: domain.DocumentEvent{Actor: human("Louis"), ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, Done: true, Filed: true, Round: 2, ThreadID: 5, Title: "Plan"},
			legacy: `{"archive_doc":"archiver","document":9,"fil":5,"fini":true,"par":"humain","qui":"Louis","range":true,"round":2,"titre":"Plan","travail":true}`, content: `Louis finished with "Plan"`},
		{name: "document files", typed: domain.DocumentEvent{Actor: agent("worker"), Blocks: []int64{3, 4}, Deck: true, DocumentID: 9, Files: 2, LastAt: "2026-12-19T10:00:00Z", ThreadID: 5, Title: "Plan"},
			legacy: `{"blocs":[3,4],"dernier":"2026-12-19T10:00:00Z","document":9,"fichiers":2,"fil":5,"par":"agent","qui":"worker","titre":"Plan","travail":true}`, content: `worker added 2 files to "Plan"`},
		{name: "document attached", typed: domain.DocumentEvent{Action: domain.DocumentActionAttach, Actor: agent("a@m"), Deck: true, DocumentID: 9, OriginThreadID: 5, ThreadID: 6, Title: "Plan", AccessMode: "read", EffectiveAccessMode: "read"},
			legacy: `{"action":"attach","document":9,"titre":"Plan","fil":6,"origin_thread_id":5,"access_mode":"read","effective_access_mode":"read","qui":"a@m","par":"agent","travail":true}`, content: `a@m attached "Plan"`},
		{name: "document ready", typed: domain.DocumentEvent{Action: domain.DocumentActionReady, Actor: agent("a@m"), BlockCount: 4, Deck: true, DocumentID: 9, Files: 4, Nature: "decide", Round: 2, Title: "Plan"},
			legacy: `{"action":"ready","document":9,"titre":"Plan","round":2,"blocs":4,"fichiers":4,"nature":"decide","qui":"a@m","par":"agent"}`, content: `a@m made "Plan" ready`},
		{name: "document erased", typed: domain.DocumentEvent{Actor: human("Louis"), Deleted: true, Detail: "obsolete", Title: "Plan"},
			legacy: `{"by":"human","who":"Louis","title":"Plan","deleted":true,"reason":"obsolete"}`, content: `Document "Plan" permanently erased by Louis (obsolete).`},
		{name: "document deposited", typed: domain.DocumentEvent{Actor: agent("a@m"), DocumentID: 9, ThreadID: 5, Title: "Plan"},
			content: `Document "Plan" deposited by a@m`, causedBy: "a@m"},
	}
}

// renderedRows is what the web renderer shows for each row, in both languages.
type renderedRow struct {
	Text map[string]string `json:"text"`
	Who  map[string]any    `json:"who"`
}

func nodeRender(t *testing.T, rows []map[string]any) []renderedRow {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	script := `
import { pathToFileURL } from 'node:url';
import { join } from 'node:path';
import { readFileSync } from 'node:fs';
const root = process.argv[1];
const i18n = await import(pathToFileURL(join(root, 'web/js/i18n-pure.js')).href);
const events = await import(pathToFileURL(join(root, 'web/js/events-pure.js')).href);
const rows = JSON.parse(readFileSync(0, 'utf8'));
const out = rows.map((row) => {
  const res = { text: {}, who: {} };
  for (const locale of ['fr', 'en']) {
    i18n.setAppLanguage(locale);
    const r = events.eventRendering({ id: 1, kind: 'system', event: row.event || undefined, event_data: row.event_data, content: row.content || '' });
    res.text[locale] = r ? r.texte : row.content;
    res.who[locale] = r ? r.qui : null;
  }
  return res;
});
process.stdout.write(JSON.stringify(out));
`
	in, _ := json.Marshal(rows)
	cmd := exec.Command(node, "--input-type=module", "-e", script, root)
	cmd.Stdin = bytes.NewReader(in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node renderer: %v\n%s", err, stderr.String())
	}
	var out []renderedRow
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("renderer output: %v", err)
	}
	return out
}

// wireRow is the message the web client receives for a stored row.
func wireRow(t *testing.T, event string, raw []byte, content, causedBy string) map[string]any {
	t.Helper()
	var stored map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatalf("stored data %s: %v", raw, err)
		}
	}
	var in any
	if stored != nil {
		in = stored
	}
	ev, data := normalizeSystemEvent(event, in, content, causedBy)
	row := map[string]any{"event": ev, "content": content}
	if data != nil {
		row["event_data"] = data
	}
	return row
}

func TestTypedRowsRenderLikeTheLegacyRows(t *testing.T) {
	cases := renderRows()
	var rows []map[string]any
	for _, c := range cases {
		kind, raw, err := domain.EncodeThreadEvent(c.typed)
		if err != nil {
			t.Fatalf("%s: encode: %v", c.name, err)
		}
		if c.kind != "" {
			kind = domain.EventKind(c.kind)
		}
		rows = append(rows, wireRow(t, string(kind), raw, c.content, c.causedBy))
		rows = append(rows, wireRow(t, string(kind), []byte(c.legacy), c.content, c.causedBy))
	}
	rendered := nodeRender(t, rows)
	for i, c := range cases {
		typed, legacy := rendered[2*i], rendered[2*i+1]
		for _, locale := range []string{"fr", "en"} {
			if typed.Text[locale] == "" {
				t.Errorf("%s [%s]: the typed row renders nothing", c.name, locale)
			}
			if c.raw && typed.Text[locale] != c.content {
				t.Errorf("%s [%s]: expected the server text %q, got %q", c.name, locale, c.content, typed.Text[locale])
			}
			same := typed.Text[locale] == legacy.Text[locale]
			switch {
			case c.improved && same:
				t.Errorf("%s [%s]: marked improved but renders as before; drop the flag", c.name, locale)
			case !c.improved && !same:
				t.Errorf("%s [%s]: the typed row reads differently\n typed : %q\n legacy: %q", c.name, locale, typed.Text[locale], legacy.Text[locale])
			}
		}
	}
}

func TestReopenedWithoutReasonRendersLikeBefore(t *testing.T) {
	event, raw, err := domain.ReopenedLine(domain.HumanEventActor("louis@agora"), "")
	if err != nil || event != "reopened" || raw != nil {
		t.Fatalf("ReopenedLine without reason = %q %s %v", event, raw, err)
	}
	rows := []map[string]any{
		wireRow(t, event, raw, "Thread reopened by operator.", "louis@agora"),
		wireRow(t, "reopened", nil, "Thread reopened by operator.", "louis@agora"),
	}
	out := nodeRender(t, rows)
	for _, l := range []string{"fr", "en"} {
		if out[0].Text[l] != out[1].Text[l] {
			t.Errorf("[%s] %q != %q", l, out[0].Text[l], out[1].Text[l])
		}
	}
}

func TestSharedHandoffLineKeepsTheLegacyKeysOfATypedRow(t *testing.T) {
	_, raw, err := domain.EncodeThreadEvent(domain.InvitedEvent{Cause: domain.InviteCauseHandoff,
		Handoff: &domain.HandoffDetail{HandoffID: 3, Predecessor: "a@m#abcde", Successor: "a@m#fghij", PredecessorSessionID: 7, SuccessorSessionID: 8, Reason: "private"}})
	if err != nil {
		t.Fatal(err)
	}
	_, data := normalizeSystemEvent("invited", mustMap(t, raw), "", "")
	content, shared := domain.SharedHandoffLine(data)
	if shared["ancienne"] != "a@m#abcde" || shared["releve"] != "a@m#fghij" || shared["par"] != "relais" {
		t.Errorf("legacy keys lost: %v", shared)
	}
	if _, leaked := shared["reason"]; leaked {
		t.Errorf("private reason kept: %v", shared)
	}
	if content != domain.HandoffLineContent("a@m#abcde", "a@m#fghij") {
		t.Errorf("content = %q", content)
	}
}

func mustMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
