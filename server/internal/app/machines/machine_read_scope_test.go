package machines

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type machineListScopeStubRepo struct {
	machinesports.Machines
	lastOwnerFilter int64
	called          bool
}

func (r *machineListScopeStubRepo) ListMachines(_ context.Context, ownerUserID int64, _ bool) ([]domain.Machine, error) {
	r.called = true
	r.lastOwnerFilter = ownerUserID
	return []domain.Machine{{ID: 1, OwnerUserID: ownerUserID}}, nil
}

func TestListMachinesScopesAdminToOwnerWhileAdminListRemainsGlobal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &machineListScopeStubRepo{}
	svc := NewService(Stores{Machines: repo})

	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 7, PlatformAdmin: true}
	member := domain.Actor{Kind: domain.ActorOperator, UserID: 8, PlatformAdmin: false}

	// Working list scopes even a platform administrator strictly to their own user ID.
	if _, err := svc.ListMachines(ctx, admin, false); err != nil {
		t.Fatalf("ListMachines(admin): %v", err)
	}
	if repo.lastOwnerFilter != 7 {
		t.Fatalf("ListMachines(admin) ownerFilter = %d, want 7", repo.lastOwnerFilter)
	}

	// Admin-only machine inventory passes 0 (all owners) and rejects non-admins.
	if _, err := svc.ListAdminMachines(ctx, admin, false); err != nil {
		t.Fatalf("ListAdminMachines(admin): %v", err)
	}
	if repo.lastOwnerFilter != 0 {
		t.Fatalf("ListAdminMachines(admin) ownerFilter = %d, want 0", repo.lastOwnerFilter)
	}

	_, err := svc.ListAdminMachines(ctx, member, false)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.HTTPStatus() != 403 || ref.Code != apiv3.CodeNotOperator {
		t.Fatalf("ListAdminMachines(member): got %v, want 403 not_operator", err)
	}
}
