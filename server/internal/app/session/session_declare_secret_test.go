package session

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type declareFakeStore struct {
	sessionports.Lifecycle
	sessionports.SessionBindings
	sessionports.Queries
	rows     []domain.SessionDetail
	linked   map[int64]int64 // new session -> closed session
	writes   int
	accepted []string
	// beforeBind runs once just before a bind, as a concurrent declaration would.
	beforeBind func()
}

func (f *declareFakeStore) row(id int64) *domain.SessionDetail {
	for i := range f.rows {
		if f.rows[i].ID == id {
			return &f.rows[i]
		}
	}
	return nil
}

func (f *declareFakeStore) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if r := f.row(id); r != nil {
		return *r, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (f *declareFakeStore) FindActiveSessionByKey(_ context.Context, _ int64, key string) (domain.SessionDetail, error) {
	for _, r := range f.rows {
		if r.SessionKey == key && r.EndedAt == nil {
			return r, nil
		}
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (f *declareFakeStore) FindResumableSession(_ context.Context, _ int64, key string) (domain.SessionDetail, error) {
	for i := len(f.rows) - 1; i >= 0; i-- {
		if f.rows[i].SessionKey == key && f.rows[i].EndedAt != nil {
			return f.rows[i], nil
		}
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (f *declareFakeStore) GetOrCreateAgent(_ context.Context, machineID int64, agentType, name, repo string, _ time.Time) (domain.Agent, error) {
	f.writes++
	return domain.Agent{ID: 1, MachineID: machineID, AgentType: agentType, Name: name, Repo: repo}, nil
}

func (f *declareFakeStore) FindRoleHolder(context.Context, int64, string, int64) (*domain.SessionDetail, error) {
	return nil, nil
}

func (f *declareFakeStore) CreateSession(_ context.Context, s domain.Session) (domain.Session, error) {
	f.writes++
	s.ID = int64(len(f.rows) + 1)
	f.rows = append(f.rows, domain.SessionDetail{Session: s})
	return s, nil
}

func (f *declareFakeStore) LinkResumedSession(_ context.Context, closedID, newID int64, _ time.Time) error {
	f.writes++
	f.linked[newID] = closedID
	return nil
}

func (f *declareFakeStore) UpdateSessionAttachment(ctx context.Context, id int64, _ *int, _, _, _ string, _ *string, _ time.Time) (domain.SessionDetail, error) {
	f.writes++
	return f.GetSessionByID(ctx, id)
}

func (f *declareFakeStore) ListWaitingInvitations(context.Context, int64, time.Time) ([]domain.WaitingInvitation, error) {
	return nil, nil
}

func (f *declareFakeStore) AcceptPendingInvitations(ctx context.Context, _, sessionID int64, _ []int64, _ time.Time) (int, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	f.writes++
	f.accepted = append(f.accepted, f.row(sessionID).Code)
	return 0, nil
}

func (f *declareFakeStore) ResolveAndLinkRepository(context.Context, int64, int64, string, string, string, string, domain.ArrivalFolder) (*int64, error) {
	f.writes++
	return nil, nil
}

func (f *declareFakeStore) SetSecretHashIfEmpty(_ context.Context, id int64, hash domain.SessionSecretHash) (bool, error) {
	if f.beforeBind != nil {
		f.beforeBind()
		f.beforeBind = nil
	}
	r := f.row(id)
	if r.SecretHash != "" {
		return false, nil
	}
	f.writes++
	r.SecretHash = hash
	return true, nil
}

type recordingAttacher struct {
	calls  int
	onCall func(sessionID int64)
}

func (a *recordingAttacher) AttachDeclaredSession(_ context.Context, _ int64, sess domain.SessionDetail, _ *int64) error {
	a.calls++
	if a.onCall != nil {
		a.onCall(sess.ID)
	}
	return nil
}

const declareKey = "conversation-1"

// Hashes of three different secrets.
func declareHash(t *testing.T, fill byte) domain.SessionSecretHash {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{fill}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	return domain.HashSessionSecret(secret)
}

func openRow(hash domain.SessionSecretHash) []domain.SessionDetail {
	return []domain.SessionDetail{{Session: domain.Session{ID: 1, Code: "first", SessionKey: declareKey, SecretHash: hash}}}
}

func closedRow(hash domain.SessionSecretHash) []domain.SessionDetail {
	rows := openRow(hash)
	ended := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows[0].EndedAt = &ended
	return rows
}

func newDeclareService(rows []domain.SessionDetail) (*Service, *declareFakeStore, *recordingAttacher) {
	store := &declareFakeStore{rows: rows, linked: map[int64]int64{}}
	svc := NewService(bindStubTxManager{}, Stores{Lifecycle: store, Bindings: store, Queries: store, Secrets: store},
		nil, bindStubClock{now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}, "test")
	attacher := &recordingAttacher{}
	svc.SetSpawnAttacher(attacher)
	return svc, store, attacher
}

func declareWith(svc *Service, key string, actionID *int64, current, previous domain.SessionSecretHash) (DeclareSessionResult, error) {
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 3, MachineName: "box"}
	return svc.DeclareSession(context.Background(), actor, DeclareSessionInput{
		AgentType: "claude-code", Repo: "example/repo", SessionKey: key, ActionID: actionID,
		SecretHash: current, PreviousSecretHash: previous,
	})
}

func TestInvitationsAreAcceptedUnderTheCodeTheLaunchGives(t *testing.T) {
	t.Parallel()
	svc, store, attacher := newDeclareService(nil)
	attacher.onCall = func(sessionID int64) { store.row(sessionID).Code = "shared" }
	res, err := declareWith(svc, declareKey, nil, "", "")
	if err != nil {
		t.Fatalf("declare: %v", err)
	}
	if res.Session.Code != "shared" || !slices.Equal(store.accepted, []string{"shared"}) {
		t.Fatalf("code = %q, invitations accepted under %v", res.Session.Code, store.accepted)
	}
}

func TestInvitationsAreAcceptedWhenTheMachineHangsUpDuringTheAttachment(t *testing.T) {
	t.Parallel()
	svc, store, attacher := newDeclareService(nil)
	ctx, hangUp := context.WithCancel(context.Background())
	attacher.onCall = func(int64) { hangUp() }
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 3, MachineName: "box"}
	if _, err := svc.DeclareSession(ctx, actor, DeclareSessionInput{AgentType: "claude-code", Repo: "example/repo", SessionKey: declareKey}); err != nil {
		t.Fatalf("declare: %v", err)
	}
	if len(store.accepted) != 1 {
		t.Fatalf("invitations accepted %d times, want once", len(store.accepted))
	}
}

func TestDeclareSessionAppliesTheSecretRule(t *testing.T) {
	t.Parallel()
	a, b, c := declareHash(t, 1), declareHash(t, 2), declareHash(t, 3)

	cases := []struct {
		name              string
		rows              []domain.SessionDetail
		key               string
		current, previous domain.SessionSecretHash
		outcome           string
		secret            apiv3.SessionSecretOutcome
		ignored           string // field of the only ignored entry, "" for none
		stored            domain.SessionSecretHash
	}{
		{name: "new, no secret", key: declareKey, outcome: "created", secret: "none"},
		{name: "new, secret", key: declareKey, current: a, outcome: "created", secret: "adopted", stored: a},
		{name: "no key, secret", current: a, outcome: "created", secret: "adopted", stored: a},
		{name: "open unprotected, no secret", rows: openRow(""), key: declareKey, outcome: "attached", secret: "none"},
		{name: "open unprotected, secret", rows: openRow(""), key: declareKey, current: a, outcome: "attached", secret: "adopted", stored: a},
		{name: "open protected, same secret", rows: openRow(a), key: declareKey, current: a, outcome: "attached", secret: "adopted", stored: a},
		{name: "open protected, previous proves", rows: openRow(a), key: declareKey, current: b, previous: a, outcome: "attached", secret: "kept", ignored: "session_secret", stored: a},
		{name: "open protected, only previous", rows: openRow(a), key: declareKey, previous: a, outcome: "attached", secret: "kept", stored: a},
		{name: "closed unprotected, no secret", rows: closedRow(""), key: declareKey, outcome: "resumed", secret: "none"},
		{name: "closed unprotected, secret", rows: closedRow(""), key: declareKey, current: a, outcome: "resumed", secret: "adopted", stored: a},
		{name: "closed protected, proven", rows: closedRow(a), key: declareKey, current: b, previous: a, outcome: "resumed", secret: "adopted", stored: b},
		{name: "closed protected, wrong previous", rows: closedRow(a), key: declareKey, current: b, previous: c, outcome: "created", secret: "adopted", ignored: "session_key", stored: b},
		{name: "closed protected, no secret", rows: closedRow(a), key: declareKey, outcome: "created", secret: "none", ignored: "session_key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, store, _ := newDeclareService(tc.rows)
			res, err := declareWith(svc, tc.key, nil, tc.current, tc.previous)
			if err != nil {
				t.Fatalf("declare: %v", err)
			}
			if res.Outcome != tc.outcome || res.SecretOutcome != tc.secret {
				t.Errorf("outcome = %s/%s, want %s/%s", res.Outcome, res.SecretOutcome, tc.outcome, tc.secret)
			}
			if stored := store.row(res.Session.ID).SecretHash; string(stored) != string(tc.stored) {
				t.Errorf("the stored hash is not the expected one")
			}
			var ignored string
			for _, ig := range res.Ignored {
				ignored += ig.Field
				if ig.Why == "" {
					t.Errorf("ignored %s has no reason", ig.Field)
				}
			}
			if ignored != tc.ignored {
				t.Errorf("ignored = %q, want %q", ignored, tc.ignored)
			}
			resumed := tc.outcome == "resumed"
			if _, linked := store.linked[res.Session.ID]; linked != resumed || (res.RelaunchOf != nil) != resumed {
				t.Errorf("linked = %v, relaunch_of = %v, want resumed %v", linked, res.RelaunchOf, resumed)
			}
			if tc.key == "" {
				return
			}
			again, err := declareWith(svc, tc.key, nil, tc.current, tc.previous)
			if err != nil {
				t.Fatalf("second declaration: %v", err)
			}
			if again.Session.ID != res.Session.ID || again.SecretOutcome != res.SecretOutcome {
				t.Errorf("second declaration = session %d %s, want %d %s", again.Session.ID, again.SecretOutcome, res.Session.ID, res.SecretOutcome)
			}
		})
	}
}

func TestRefusedDeclarationWritesNothing(t *testing.T) {
	t.Parallel()
	a, b, c := declareHash(t, 1), declareHash(t, 2), declareHash(t, 3)
	for name, sent := range map[string][2]domain.SessionSecretHash{
		"no secret":      {"", ""},
		"wrong secret":   {b, ""},
		"wrong previous": {b, c},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, store, attacher := newDeclareService(openRow(a))
			action := int64(9)
			_, err := declareWith(svc, declareKey, &action, sent[0], sent[1])
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSessionProofRequired || refusal.Status != 403 {
				t.Fatalf("got %v, want 403 session_proof_required", err)
			}
			if store.writes != 0 || attacher.calls != 0 || len(store.rows) != 1 {
				t.Fatalf("refused declaration: %d writes, %d attachments, %d sessions", store.writes, attacher.calls, len(store.rows))
			}
		})
	}
}

// Two declarations read an unprotected session, the other one binds first: the
// answer follows the hash really stored.
func TestDeclareSessionJudgesAgainWhenAnotherBoundFirst(t *testing.T) {
	t.Parallel()
	a, b := declareHash(t, 1), declareHash(t, 2)

	svc, store, _ := newDeclareService(openRow(""))
	store.beforeBind = func() { store.rows[0].SecretHash = b }
	if _, err := declareWith(svc, declareKey, nil, a, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("another secret was bound first: got %v, want a refusal", err)
	}
	if store.writes != 0 {
		t.Fatalf("refused declaration made %d writes", store.writes)
	}

	svc, store, _ = newDeclareService(openRow(""))
	store.beforeBind = func() { store.rows[0].SecretHash = a }
	res, err := declareWith(svc, declareKey, nil, a, "")
	if err != nil || res.SecretOutcome != apiv3.SessionSecretAdopted {
		t.Fatalf("the same secret was bound first: got %s, %v, want adopted", res.SecretOutcome, err)
	}
}
