package session

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
)

type bindStubTxManager struct{}

func (bindStubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (bindStubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type bindStubClock struct{ now time.Time }

func (c bindStubClock) Now() time.Time { return c.now }

type bindStubSessionRepo struct {
	sessionports.Lifecycle
	sessionports.SessionBindings
	sessionports.Queries
	created []domain.Session
	nextID  int64
	// agentTypes records the agent type of each declaration.
	agentTypes []string
}

func (r *bindStubSessionRepo) GetOrCreateAgent(_ context.Context, machineID int64, agentType, name, repo string, now time.Time) (domain.Agent, error) {
	r.agentTypes = append(r.agentTypes, agentType)
	return domain.Agent{ID: 1, MachineID: machineID, AgentType: agentType, Name: name, Repo: repo, CreatedAt: now, LastSeenAt: now}, nil
}

func (r *bindStubSessionRepo) FindRoleHolder(context.Context, int64, string, int64) (*domain.SessionDetail, error) {
	return nil, nil
}

func (r *bindStubSessionRepo) FindActiveSessionByKey(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *bindStubSessionRepo) CreateSession(_ context.Context, s domain.Session) (domain.Session, error) {
	r.nextID++
	s.ID = r.nextID
	r.created = append(r.created, s)
	return s, nil
}

func (r *bindStubSessionRepo) ResumeClosedSessionByKey(context.Context, int64, string, int64, time.Time) (*domain.SessionDetail, error) {
	return nil, nil
}

func (r *bindStubSessionRepo) AcceptPendingInvitations(context.Context, int64, int64, time.Time) (int, error) {
	return 0, nil
}

func (r *bindStubSessionRepo) ResolveAndLinkRepository(context.Context, int64, int64, string, string, string, string, domain.ArrivalFolder) (*int64, error) {
	return nil, nil
}

type bindStubInstallLookup struct {
	byTool map[string]domain.Installation
}

func (l bindStubInstallLookup) FindInstallationByMachineAndTool(_ context.Context, _ int64, tool string) (domain.Installation, error) {
	if inst, ok := l.byTool[tool]; ok {
		return inst, nil
	}
	return domain.Installation{}, domain.ErrNotFound
}

func TestDeclareSessionAccountBindingAtCreation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 3, MachineName: "box"}

	instRepo := bindStubInstallLookup{
		byTool: map[string]domain.Installation{
			"claude-code": {
				ID:   10,
				Tool: "claude-code",
				Accounts: []domain.InstallationAccount{
					{InstallationID: 10, ToolAccountID: 100},
				},
			},
			"opencode": {
				ID:   20,
				Tool: "opencode",
				Accounts: []domain.InstallationAccount{
					{InstallationID: 20, ToolAccountID: 201},
					{InstallationID: 20, ToolAccountID: 202},
				},
			},
		},
	}

	sessRepo := &bindStubSessionRepo{}
	svc := NewService(bindStubTxManager{}, Stores{
		Lifecycle:     sessRepo,
		Bindings:      sessRepo,
		Queries:       sessRepo,
		Installations: instRepo,
	}, nil, bindStubClock{now: now}, "test")

	// Alias "claude" normalizes to "claude-code" and binds its single account.
	resSingle, err := svc.DeclareSession(context.Background(), actor, DeclareSessionInput{
		AgentType: "claude",
		Adapter:   "claude",
		Repo:      "example/repo",
	})
	if err != nil {
		t.Fatalf("DeclareSession(claude): %v", err)
	}
	if resSingle.Session.InstallationID == nil || *resSingle.Session.InstallationID != 10 {
		t.Fatalf("claude InstallationID = %v, want 10", resSingle.Session.InstallationID)
	}
	if resSingle.Session.ToolAccountID == nil || *resSingle.Session.ToolAccountID != 100 {
		t.Fatalf("claude ToolAccountID = %v, want 100", resSingle.Session.ToolAccountID)
	}

	// Multi-account installation binds installation_id but leaves tool_account_id nil.
	resMulti, err := svc.DeclareSession(context.Background(), actor, DeclareSessionInput{
		AgentType: "opencode",
		Adapter:   "opencode",
		Repo:      "example/repo",
	})
	if err != nil {
		t.Fatalf("DeclareSession(opencode): %v", err)
	}
	if resMulti.Session.InstallationID == nil || *resMulti.Session.InstallationID != 20 {
		t.Fatalf("opencode InstallationID = %v, want 20", resMulti.Session.InstallationID)
	}
	if resMulti.Session.ToolAccountID != nil {
		t.Fatalf("opencode ToolAccountID = %v, want nil", *resMulti.Session.ToolAccountID)
	}
}
