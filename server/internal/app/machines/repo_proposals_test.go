package machines

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func TestProposeRepository_AuthAndMachineValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

	t.Run("rejects liaison session", func(t *testing.T) {
		repo := &repoApprovalFakeRepo{isLiaison: true}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		_, err := svc.ProposeRepository(context.Background(), domain.Actor{
			Kind:      domain.ActorSession,
			UserID:    1,
			SessionID: 55,
			AgentType: "claude-code",
		}, ProposeRepositoryInput{Path: "/srv/work/app", Now: now})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || ref.Code != apiv3.CodeAccessDenied {
			t.Fatalf("got %v, want 403 access_denied", err)
		}
	})

	t.Run("unknown machine returns 404 no_machine", func(t *testing.T) {
		repo := &repoApprovalFakeRepo{proposalTargetEr: domain.ErrNotFound}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		_, err := svc.ProposeRepository(context.Background(), domain.Actor{
			Kind:        domain.ActorSession,
			UserID:      1,
			MachineID:   10,
			MachineName: "box-1",
			SessionID:   55,
			AgentType:   "claude-code",
		}, ProposeRepositoryInput{Path: "/srv/work/app", Now: now})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != apiv3.CodeNoMachine {
			t.Fatalf("got %v, want 404 no_machine", err)
		}
	})

	t.Run("retired machine returns 409 machine_retired", func(t *testing.T) {
		retiredAt := now.Add(-time.Hour)
		repo := &repoApprovalFakeRepo{
			proposalTarget: machinesports.ProposalMachineTarget{
				MachineID:   10,
				MachineName: "oldbox",
				OwnerUserID: 1,
				Kind:        "machine",
				RetiredAt:   &retiredAt,
			},
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		_, err := svc.ProposeRepository(context.Background(), domain.Actor{
			Kind:        domain.ActorSession,
			UserID:      1,
			MachineID:   10,
			MachineName: "box-1",
			SessionID:   55,
			AgentType:   "claude-code",
		}, ProposeRepositoryInput{Path: "/srv/work/app", Machine: "oldbox", Now: now})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodeMachineRetired {
			t.Fatalf("got %v, want 409 machine_retired", err)
		}
	})
}

func TestProposeRepository_StatesAndTrustedRootNeverAutoApproved(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      7,
		MachineID:   10,
		MachineName: "devbox",
		SessionID:   99,
		AgentName:   "dev",
		AgentType:   "claude-code",
	}
	target := machinesports.ProposalMachineTarget{
		MachineID:   10,
		MachineName: "devbox",
		OwnerUserID: 7,
		Kind:        "machine",
	}

	t.Run("already confirmed returns 200 already_confirmed without upsert", func(t *testing.T) {
		repo := &repoApprovalFakeRepo{
			proposalTarget: target,
			inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
				{MachineID: 10, Kind: "root", Key: "/srv/work", State: "confirmed", DecidedAt: now},
				{MachineID: 10, Kind: "repository", Key: "/srv/work/app", State: "confirmed", DecidedAt: now},
			},
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		res, err := svc.ProposeRepository(context.Background(), actor, ProposeRepositoryInput{
			Path: "/srv/work/app/",
			Now:  now,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Status != domain.RepoProposalStatusAlreadyConfirmed || res.State != domain.RepoProposalStateConfirmed || res.Recorded || repo.upsertCalls != 0 {
			t.Fatalf("unexpected result: %+v (upsertCalls=%d)", res, repo.upsertCalls)
		}
	})

	t.Run("already excluded returns 409 repository_excluded", func(t *testing.T) {
		repo := &repoApprovalFakeRepo{
			proposalTarget: target,
			inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
				{MachineID: 10, Kind: "root", Key: "/srv/work", State: "confirmed", DecidedAt: now},
				{MachineID: 10, Kind: "repository", Key: "/srv/work/secret", State: "excluded", DecidedAt: now},
			},
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		_, err := svc.ProposeRepository(context.Background(), actor, ProposeRepositoryInput{
			Path: "/srv/work/secret",
			Now:  now,
		})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodeRepositoryExcluded || repo.upsertCalls != 0 {
			t.Fatalf("got %v (upsertCalls=%d), want 409 repository_excluded", err, repo.upsertCalls)
		}
	})

	t.Run("under trusted_root stays pending detected and never auto-approved", func(t *testing.T) {
		repo := &repoApprovalFakeRepo{
			proposalTarget: target,
			inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
				{MachineID: 10, Kind: "root", Key: "/srv/trusted", State: "confirmed", DecidedAt: now},
				{MachineID: 10, Kind: "trusted_root", Key: "/srv/trusted", State: "confirmed", DecidedAt: now},
			},
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		res, err := svc.ProposeRepository(context.Background(), actor, ProposeRepositoryInput{
			Path: "/srv/trusted/plain-folder/",
			Name: "  Plain Folder  ",
			Now:  now,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Status != domain.RepoProposalStatusPending || res.State != domain.RepoProposalStateDetected || !res.Recorded {
			t.Fatalf("unexpected result: %+v", res)
		}
		if res.Key != "/srv/trusted/plain-folder" || res.Name != "Plain Folder" || repo.upsertCalls != 1 {
			t.Fatalf("unexpected key/name/calls: %+v (calls=%d)", res, repo.upsertCalls)
		}
		if res.RequestedAt == nil || !res.RequestedAt.Equal(now) {
			t.Fatalf("expected requested_at=%v, got %v", now, res.RequestedAt)
		}
	})
}
