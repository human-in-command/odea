package ui

import (
	"context"
	"errors"
	"testing"

	uiports "odea/server/internal/ports/ui"
)

type unreadLiaisonSession struct {
	uiports.UIAvailabilitiesWriteRepository
	err     error
	revoked bool
}

func (r *unreadLiaisonSession) GetAvailabilityForMutation(context.Context, int64, int64) (uiports.UIAvailabilityMutationRow, error) {
	liaison := int64(31)
	return uiports.UIAvailabilityMutationRow{LiaisonSessionID: &liaison}, nil
}

func (r *unreadLiaisonSession) GetOpenSessionCode(context.Context, int64) (string, bool, error) {
	return "", false, r.err
}

func (r *unreadLiaisonSession) RevokeAvailabilityTx(context.Context, uiports.RevokeAvailabilityTxParams) ([]int64, error) {
	r.revoked = true
	return nil, nil
}

func TestRevokeIsRefusedBeforeWritingWhenTheLiaisonSessionIsUnread(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	repo := &unreadLiaisonSession{err: down}
	svc := NewService(Stores{AvailabilitiesWrite: repo}, nil, "test")
	if _, err := svc.RevokeAvailability(context.Background(), 7, 3); !errors.Is(err, down) {
		t.Fatalf("err = %v, want %v", err, down)
	}
	if repo.revoked {
		t.Fatal("the availability was revoked although the answer could not name its liaison session")
	}
}
