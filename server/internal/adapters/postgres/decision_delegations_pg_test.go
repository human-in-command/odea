package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestDecisionDelegationConcurrentWithdrawalBlocksAcceptance(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var ownerID, machineID, agentID, sessionID, instID, accountID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&ownerID, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, ownerID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'tool-a', 'worker', 'demo') RETURNING id`, machineID)
	seed(&sessionID, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'ab12c', 'cli', 'poll') RETURNING id`, agentID)
	seed(&instID, `INSERT INTO installations (machine_id, tool, version) VALUES ($1, 'tool-b', '1.0.0') RETURNING id`, machineID)
	seed(&accountID, `INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key) VALUES ($1, 'prov-free', 'Free Plan', 'subscription', 'free', 'prov-free:box') RETURNING id`, ownerID)
	if _, err := pool.Exec(ctx, `INSERT INTO installation_accounts (installation_id, tool_account_id, is_default) VALUES ($1, $2, TRUE)`, instID, accountID); err != nil {
		t.Fatalf("bind installation account: %v", err)
	}

	repo := postgres.NewUIRepo(pool)
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	delegationID, err := repo.CreateDecisionDelegationTx(ctx, uiports.CreateDecisionDelegationParams{
		OwnerUserID: ownerID,
		AgentID:     agentID,
		AgentHandle: "worker@box",
		Kind:        domain.DecisionDelegationAcceptFreeTool,
		MachineIDs:  []int64{machineID},
		ExpiresAt:   now.Add(24 * time.Hour),
		Now:         now,
	})
	if err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	actor := domain.Actor{
		Kind: domain.ActorSession, UserID: ownerID, UserLogin: "alice",
		SessionID: sessionID, SessionCode: "ab12c", AgentID: agentID, AgentName: "worker", AgentType: "tool-a", MachineName: "box",
	}

	startGate := make(chan struct{})
	var (
		wg          sync.WaitGroup
		withdrawErr error
		acceptErr   error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-startGate
		_, withdrawErr = repo.WithdrawDecisionDelegationTx(ctx, ownerID, delegationID, now.Add(time.Second))
	}()
	go func() {
		defer wg.Done()
		<-startGate
		_, acceptErr = repo.AcceptDelegatedFreeToolTx(ctx, uiports.DelegatedFreeToolTxParams{
			OwnerUserID: ownerID,
			AgentID:     agentID,
			SessionID:   sessionID,
			MachineName: "box",
			Tool:        "tool-b",
			DecidedBy:   domain.FormatDelegatedDecider(actor),
			Now:         now.Add(2 * time.Second),
		}, func(state uiports.DelegatedFreeToolContext) (domain.DecisionDelegation, error) {
			chosen, ref := domain.CheckDelegatedFreeToolAcceptance(domain.DelegatedToolAcceptanceInput{
				Actor:              actor,
				MachineID:          state.MachineID,
				MachineName:        state.MachineName,
				MachineOwnerUserID: state.MachineOwnerUserID,
				MachineRetired:     state.MachineRetired,
				Tool:               "tool-b",
				ToolInstalled:      state.ToolInstalled,
				ToolState:          state.ToolState,
				Accounts:           state.Accounts,
				Delegations:        state.Delegations,
				Now:                now.Add(2 * time.Second),
			})
			if ref != nil {
				return domain.DecisionDelegation{}, ref
			}
			return chosen, nil
		})
	}()
	close(startGate)
	wg.Wait()

	if withdrawErr != nil {
		t.Fatalf("withdraw error: %v", withdrawErr)
	}
	if _, postWithdrawErr := repo.AcceptDelegatedFreeToolTx(ctx, uiports.DelegatedFreeToolTxParams{
		OwnerUserID: ownerID,
		AgentID:     agentID,
		SessionID:   sessionID,
		MachineName: "box",
		Tool:        "tool-b",
		DecidedBy:   domain.FormatDelegatedDecider(actor),
		Now:         now.Add(3 * time.Second),
	}, func(state uiports.DelegatedFreeToolContext) (domain.DecisionDelegation, error) {
		chosen, ref := domain.CheckDelegatedFreeToolAcceptance(domain.DelegatedToolAcceptanceInput{
			Actor:              actor,
			MachineID:          state.MachineID,
			MachineName:        state.MachineName,
			MachineOwnerUserID: state.MachineOwnerUserID,
			MachineRetired:     state.MachineRetired,
			Tool:               "tool-b",
			ToolInstalled:      state.ToolInstalled,
			ToolState:          state.ToolState,
			Accounts:           state.Accounts,
			Delegations:        state.Delegations,
			Now:                now.Add(3 * time.Second),
		})
		if ref != nil {
			return domain.DecisionDelegation{}, ref
		}
		return chosen, nil
	}); postWithdrawErr == nil {
		t.Fatal("expected refusal after withdrawal is written")
	}

	if acceptErr == nil {
		var decidedBy string
		if err := pool.QueryRow(ctx, `SELECT decided_by FROM inventory_choices WHERE machine_id = $1 AND kind = 'tool' AND key = 'tool-b'`, machineID).Scan(&decidedBy); err != nil {
			t.Fatalf("read decided_by: %v", err)
		}
		if decidedBy != "worker@box#ab12c" {
			t.Fatalf("decided_by = %q, want worker@box#ab12c", decidedBy)
		}
	}
}

func TestDecisionDelegationWithdrawalCommittedBeforeUseBlocksAcceptance(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var ownerID, machineID, agentID, sessionID, instID, accountID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&ownerID, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, ownerID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'tool-a', 'worker', 'demo') RETURNING id`, machineID)
	seed(&sessionID, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'ab12c', 'cli', 'poll') RETURNING id`, agentID)
	seed(&instID, `INSERT INTO installations (machine_id, tool, version) VALUES ($1, 'tool-b', '1.0.0') RETURNING id`, machineID)
	seed(&accountID, `INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key) VALUES ($1, 'prov-free', 'Free Plan', 'subscription', 'free', 'prov-free:box') RETURNING id`, ownerID)
	if _, err := pool.Exec(ctx, `INSERT INTO installation_accounts (installation_id, tool_account_id, is_default) VALUES ($1, $2, TRUE)`, instID, accountID); err != nil {
		t.Fatalf("bind installation account: %v", err)
	}

	repo := postgres.NewUIRepo(pool)
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	delegationID, err := repo.CreateDecisionDelegationTx(ctx, uiports.CreateDecisionDelegationParams{
		OwnerUserID: ownerID,
		AgentID:     agentID,
		AgentHandle: "worker@box",
		Kind:        domain.DecisionDelegationAcceptFreeTool,
		MachineIDs:  []int64{machineID},
		ExpiresAt:   now.Add(24 * time.Hour),
		Now:         now,
	})
	if err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin withdrawal tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		UPDATE decision_delegations
		SET withdrawn_at = $1, withdrawn_by = $2
		WHERE id = $3
	`, now.Add(time.Second), ownerID, delegationID); err != nil {
		t.Fatalf("update withdrawal in tx: %v", err)
	}

	actor := domain.Actor{
		Kind: domain.ActorSession, UserID: ownerID, UserLogin: "alice",
		SessionID: sessionID, SessionCode: "ab12c", AgentID: agentID, AgentName: "worker", AgentType: "tool-a", MachineName: "box",
	}
	acceptDone := make(chan error, 1)
	go func() {
		_, err := repo.AcceptDelegatedFreeToolTx(ctx, uiports.DelegatedFreeToolTxParams{
			OwnerUserID: ownerID,
			AgentID:     agentID,
			SessionID:   sessionID,
			MachineName: "box",
			Tool:        "tool-b",
			DecidedBy:   domain.FormatDelegatedDecider(actor),
			Now:         now.Add(2 * time.Second),
		}, func(state uiports.DelegatedFreeToolContext) (domain.DecisionDelegation, error) {
			chosen, ref := domain.CheckDelegatedFreeToolAcceptance(domain.DelegatedToolAcceptanceInput{
				Actor:              actor,
				MachineID:          state.MachineID,
				MachineName:        state.MachineName,
				MachineOwnerUserID: state.MachineOwnerUserID,
				MachineRetired:     state.MachineRetired,
				Tool:               "tool-b",
				ToolInstalled:      state.ToolInstalled,
				ToolState:          state.ToolState,
				Accounts:           state.Accounts,
				Delegations:        state.Delegations,
				Now:                now.Add(2 * time.Second),
			})
			if ref != nil {
				return domain.DecisionDelegation{}, ref
			}
			return chosen, nil
		})
		acceptDone <- err
	}()

	select {
	case earlyErr := <-acceptDone:
		t.Fatalf("acceptance returned before withdrawal committed: %v", earlyErr)
	case <-time.After(150 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit withdrawal tx: %v", err)
	}
	gotErr := <-acceptDone
	if gotErr == nil {
		t.Fatal("expected refusal once withdrawal committed")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory_choices WHERE machine_id = $1 AND kind = 'tool' AND key = 'tool-b'`, machineID).Scan(&count); err != nil {
		t.Fatalf("count inventory_choices: %v", err)
	}
	if count != 0 {
		t.Fatalf("inventory_choices rows = %d, want 0 after withdrawal", count)
	}
}
