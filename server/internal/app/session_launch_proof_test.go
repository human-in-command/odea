package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type proofTx struct{ ports.TxManager }

func (proofTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// proofSessions is an in-memory session table, shared by the declaration and by
// the launch attachment.
type proofSessions struct {
	sessionports.Lifecycle
	sessionports.SessionBindings
	rows []domain.SessionDetail
}

func (f *proofSessions) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if id < 1 || int(id) > len(f.rows) {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return f.rows[id-1], nil
}

func (f *proofSessions) ListActiveSessions(context.Context, domain.SessionFilter) ([]domain.SessionDetail, error) {
	return nil, nil
}

func (f *proofSessions) FindActiveSessionByKey(_ context.Context, _ int64, key string) (domain.SessionDetail, error) {
	for _, r := range f.rows {
		if r.SessionKey == key && r.EndedAt == nil {
			return r, nil
		}
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (f *proofSessions) FindResumableSession(_ context.Context, agentID int64, key string) (domain.SessionDetail, error) {
	for _, r := range slices.Backward(f.rows) {
		if r.AgentID == agentID && r.SessionKey == key && slices.Contains(domain.ResumableClosedEndReasons(), r.EndReason) {
			return r, nil
		}
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (f *proofSessions) GetOrCreateAgent(_ context.Context, machineID int64, agentType, name, repo string, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 1, MachineID: machineID, AgentType: agentType, Name: name, Repo: repo}, nil
}

func (f *proofSessions) CreateSession(_ context.Context, s domain.Session) (domain.Session, error) {
	s.ID = int64(len(f.rows) + 1)
	f.rows = append(f.rows, domain.SessionDetail{Session: s, MachineID: 3, MachineName: "box"})
	return s, nil
}

func (f *proofSessions) LinkResumedSession(_ context.Context, _, newID int64, _ time.Time) error {
	f.rows[newID-1].RelaunchState = string(domain.RelaunchStateRestarted)
	return nil
}

func (f *proofSessions) UpdateSessionAttachment(ctx context.Context, id int64, _ *int, _, _, _ string, _ *string, _ time.Time) (domain.SessionDetail, error) {
	return f.GetSessionByID(ctx, id)
}

func (f *proofSessions) ListWaitingInvitations(context.Context, int64, time.Time) ([]domain.WaitingInvitation, error) {
	return nil, nil
}

func (f *proofSessions) AcceptPendingInvitations(context.Context, int64, int64, []int64, time.Time) (int, error) {
	return 0, nil
}

func (f *proofSessions) ResolveAndLinkRepository(context.Context, int64, int64, string, string, string, string, domain.ArrivalFolder) (*int64, error) {
	return nil, nil
}

func (f *proofSessions) SetSecretHashIfEmpty(_ context.Context, id int64, hash domain.SessionSecretHash) (bool, error) {
	if f.rows[id-1].SecretHash != "" {
		return false, nil
	}
	f.rows[id-1].SecretHash = hash
	return true, nil
}

func (f *proofSessions) CloseSession(_ context.Context, id int64, reason apiv3.SessionEndReason, now time.Time) (domain.SessionDetail, error) {
	f.rows[id-1].EndedAt, f.rows[id-1].EndReason = &now, reason
	return f.rows[id-1], nil
}

func (f *proofSessions) ReplaceHibernatedEndReason(context.Context, int64, apiv3.SessionEndReason) error {
	return nil
}

type proofLaunch struct {
	sharedActionRepository
	launchports.SpawnActionRepository
	handoffports.HandoffCoreRepository
	handoffports.HandoffRelayRepository
	handoffports.HandoffInventoryRepository
	act       domain.Action
	key       string // the session_key in the launch result
	handoff   domain.Handoff
	successor int64 // session the handoff was completed with
	lines     []string
	lineData  []string
}

func (f *proofLaunch) GetActionByID(context.Context, int64) (domain.Action, error) { return f.act, nil }

func (f *proofLaunch) GetActionOwnership(context.Context, int64) (int64, int64, error) {
	return 3, 7, nil
}

func (f *proofLaunch) CompleteAction(_ context.Context, _ int64, state string, result []byte, _ time.Time) (domain.Action, error) {
	f.act.State, f.act.Result = state, result
	return f.act, nil
}

func (f *proofLaunch) FindUnattachedSpawnActionBySessionKey(_ context.Context, _ int64, key string) (domain.Action, error) {
	live := f.act.State == domain.ActionStateInProgress || f.act.State == domain.ActionStateDone
	if key != f.key || !live || f.act.TargetSessionID != nil {
		return domain.Action{}, domain.ErrNotFound
	}
	return f.act, nil
}

func (f *proofLaunch) AttachSessionToSpawnAction(_ context.Context, _, sessionID int64) (bool, error) {
	f.act.TargetSessionID = &sessionID
	return true, nil
}

func (f *proofLaunch) AutoJoinSpawnedSession(context.Context, int64, int64, int64, *int64, int64, string, []byte, time.Time) (bool, int64, error) {
	return true, 1, nil
}

func (f *proofLaunch) FailSpawnAction(_ context.Context, _ int64, result []byte, _ time.Time) (bool, error) {
	if f.act.State == domain.ActionStateFailed {
		return false, nil
	}
	f.act.State, f.act.Result = domain.ActionStateFailed, result
	return true, nil
}

func (f *proofLaunch) PostThreadSystemMessage(_ context.Context, _ int64, content, _ string, data []byte, _ time.Time) (int64, error) {
	f.lines, f.lineData = append(f.lines, content), append(f.lineData, string(data))
	return int64(len(f.lines)), nil
}

func (f *proofLaunch) GetHandoffByID(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, domain.ErrNotFound
}

func (f *proofLaunch) GetHandoffByActionID(context.Context, int64) (domain.Handoff, error) {
	return f.handoff, nil
}

func (f *proofLaunch) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, errors.New("not in this test")
}

func (f *proofLaunch) ReadSuccession(context.Context, int64, int64) (domain.Succession, error) {
	return domain.Succession{}, nil
}

func (f *proofLaunch) CompleteHandoffAttachment(_ context.Context, _, _, _, successor int64, _ string, _ []byte, _ time.Time) (bool, []domain.HandoffTransferredThread, error) {
	f.successor = successor
	return true, nil, nil
}

type proofEnv struct {
	t        *testing.T
	sessions *proofSessions
	launch   *proofLaunch
	declare  *sessionapp.Service
	orch     *launchapp.Service
}

const proofKey = "conversation-1"

var proofActor = domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 3, MachineName: "box"}

// newProofEnv has a first session, declared with hash and then ended for reason,
// and a launch in progress that hands its threads on.
func newProofEnv(t *testing.T, hash domain.SessionSecretHash, reason apiv3.SessionEndReason) *proofEnv {
	t.Helper()
	thread := int64(101)
	e := &proofEnv{t: t, sessions: &proofSessions{}, launch: &proofLaunch{
		key:     proofKey,
		act:     domain.Action{ID: 9, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateInProgress, OriginThreadID: &thread, Parameters: []byte(`{"tool":"claude-code","machine":"box","team_thread":false}`)},
		handoff: domain.Handoff{ID: 4, SessionID: 1, State: domain.HandoffStateLaunch},
	}}
	clock := ports.NewFakeClock(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	e.orch = launchapp.NewService(proofTx{}, launchapp.Stores{
		Actions:      e.launch,
		SpawnActions: e.launch,
		SpawnAttach:  e.launch,
	}, nil, nil, e.sessions, nil, nil, clock)
	e.orch.SetHandoffs(handoffapp.NewService(proofTx{}, handoffapp.Stores{
		Actions: e.launch, HandoffCore: e.launch, HandoffRelay: e.launch, HandoffInventory: e.launch,
	}, e.sessions, nil, nil, clock, e.orch))
	e.declare = sessionapp.NewService(proofTx{}, sessionapp.Stores{
		Lifecycle: e.sessions, Bindings: e.sessions, Queries: e.sessions, Secrets: e.sessions,
	}, nil, clock, "test")
	e.declareSession(proofKey, nil, hash, "")
	if _, err := e.sessions.CloseSession(context.Background(), 1, reason, clock.Now()); err != nil {
		t.Fatal(err)
	}
	e.declare.SetSpawnAttacher(e.orch)
	return e
}

func (e *proofEnv) declareSession(key string, actionID *int64, current, previous domain.SessionSecretHash) sessionapp.DeclareSessionResult {
	e.t.Helper()
	res, err := e.declare.DeclareSession(context.Background(), proofActor, sessionapp.DeclareSessionInput{
		AgentType: "claude-code", Repo: "example/repo", SessionKey: key, ActionID: actionID,
		SecretHash: current, PreviousSecretHash: previous,
	})
	if err != nil {
		e.t.Fatalf("declare: %v", err)
	}
	return res
}

func (e *proofEnv) wantTaken(sessionID int64) {
	e.t.Helper()
	if e.launch.act.TargetSessionID == nil || *e.launch.act.TargetSessionID != sessionID || e.launch.successor != sessionID {
		e.t.Fatalf("launch = %s, session %v, handoff to %d; want session %d", e.launch.act.State, e.launch.act.TargetSessionID, e.launch.successor, sessionID)
	}
}

// The launch is over, and says why, with a code and what to do.
func (e *proofEnv) wantFailedWithReason() {
	e.t.Helper()
	if e.launch.act.TargetSessionID != nil || e.launch.successor != 0 {
		e.t.Fatalf("the launch was handed to session %v (handoff to %d)", e.launch.act.TargetSessionID, e.launch.successor)
	}
	var result struct {
		Detail     string `json:"detail"`
		ReasonCode string `json:"reason_code"`
		WhatToDo   string `json:"what_to_do"`
	}
	if err := json.Unmarshal(e.launch.act.Result, &result); err != nil {
		e.t.Fatalf("launch result %q: %v", e.launch.act.Result, err)
	}
	if e.launch.act.State != domain.ActionStateFailed || result.ReasonCode != "session_proof_required" || result.Detail == "" || result.WhatToDo == "" {
		e.t.Fatalf("launch = %s with %s, want failed with a reason, a code and what to do", e.launch.act.State, e.launch.act.Result)
	}
	if len(e.launch.lines) != 1 || !strings.Contains(e.launch.lines[0], result.WhatToDo) || !strings.Contains(e.launch.lineData[0], `"reason_code":"session_proof_required"`) {
		e.t.Fatalf("thread lines = %q %q, want one that says it", e.launch.lines, e.launch.lineData)
	}
}

const (
	proofHashA = domain.SessionSecretHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	proofHashB = domain.SessionSecretHash("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
)

func actionRef(byAction bool) *int64 {
	if !byAction {
		return nil
	}
	id := int64(9)
	return &id
}

// A connector that never sent a secret takes its launch as before.
func TestLaunchOfNeverProtectedSessionIsTakenAsBefore(t *testing.T) {
	t.Parallel()
	for name, byAction := range map[string]bool{"by action": true, "by key": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newProofEnv(t, "", apiv3.SessionEndHibernated)
			e.wantTaken(e.declareSession(proofKey, actionRef(byAction), "", "").Session.ID)
		})
	}
}

// A launch whose declared session is not attached is never left in progress.
func TestUnprovenLaunchFailsWithItsReason(t *testing.T) {
	t.Parallel()
	for name, byAction := range map[string]bool{"by action": true, "by key": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newProofEnv(t, proofHashA, apiv3.SessionEndHibernated)
			first := e.declareSession(proofKey, actionRef(byAction), proofHashB, "")
			e.wantFailedWithReason()
			if again := e.declareSession(proofKey, actionRef(byAction), proofHashB, ""); again.Session.ID != first.Session.ID {
				t.Fatalf("second declaration = session %d, want %d", again.Session.ID, first.Session.ID)
			}
			e.wantFailedWithReason()
		})
	}
	t.Run("result after the declaration", func(t *testing.T) {
		t.Parallel()
		e := newProofEnv(t, proofHashA, apiv3.SessionEndHibernated)
		e.launch.key = "" // the launch has not said its session_key yet
		e.declareSession(proofKey, nil, proofHashB, "")
		if e.launch.act.State != domain.ActionStateInProgress {
			t.Fatalf("launch = %s before its result", e.launch.act.State)
		}
		if _, err := e.orch.ReportActionResult(context.Background(), proofActor, 9, launchapp.ActionResultInput{
			State: domain.ActionStateDone, Result: map[string]json.RawMessage{"session_key": json.RawMessage(`"` + proofKey + `"`)},
		}); err != nil {
			t.Fatalf("report the result: %v", err)
		}
		e.wantFailedWithReason()
	})
}

// A normal restart sends the secret it had: the session goes on, takes its
// launch, and the new secret is the one in force.
func TestRestartWithItsSecretTakesItsLaunch(t *testing.T) {
	t.Parallel()
	for name, reason := range map[string]apiv3.SessionEndReason{
		"wake of a sleeping session": apiv3.SessionEndHibernated,
		"handoff":                    apiv3.SessionEndHandoff,
	} {
		for way, byAction := range map[string]bool{"by action": true, "by key": false} {
			t.Run(name+", same key, "+way, func(t *testing.T) {
				t.Parallel()
				e := newProofEnv(t, proofHashA, reason)
				res := e.declareSession(proofKey, actionRef(byAction), proofHashB, proofHashA)
				if res.Outcome != "resumed" || res.SecretOutcome != apiv3.SessionSecretAdopted || len(res.Ignored) != 0 {
					t.Fatalf("declaration = %s/%s, ignored %v", res.Outcome, res.SecretOutcome, res.Ignored)
				}
				e.wantTaken(res.Session.ID)
				again := e.declareSession(proofKey, nil, proofHashB, "")
				if again.Session.ID != res.Session.ID || again.SecretOutcome != apiv3.SessionSecretAdopted {
					t.Fatalf("the secret in force is not the one sent at the restart")
				}
			})
			t.Run(name+", new key, "+way, func(t *testing.T) {
				t.Parallel()
				e := newProofEnv(t, proofHashA, reason)
				e.launch.key = "conversation-2"
				res := e.declareSession("conversation-2", actionRef(byAction), proofHashB, "")
				if res.Outcome != "created" || res.SecretOutcome != apiv3.SessionSecretAdopted {
					t.Fatalf("declaration = %s/%s", res.Outcome, res.SecretOutcome)
				}
				e.wantTaken(res.Session.ID)
			})
		}
	}
}

// The reply to the first declaration was lost and its session then closed: the
// same conversation declares again with the same secret, and takes its launch.
func TestDeclarationAfterALostReplyTakesItsLaunch(t *testing.T) {
	t.Parallel()
	for name, byAction := range map[string]bool{"by action": true, "by key": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newProofEnv(t, proofHashA, apiv3.SessionEndHibernated)
			res := e.declareSession(proofKey, actionRef(byAction), proofHashA, "")
			if res.Outcome != "resumed" || res.SecretOutcome != apiv3.SessionSecretAdopted || len(res.Ignored) != 0 {
				t.Fatalf("declaration = %s/%s, ignored %v", res.Outcome, res.SecretOutcome, res.Ignored)
			}
			e.wantTaken(res.Session.ID)
		})
	}
}
