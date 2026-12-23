package machines

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// claimStore simulates the state of the enrollment in the store: only an approved
// one can be claimed, and bringing its machine back closes the approved ones.
type claimStore struct {
	*enrollGoldenFake
	state string
}

func (s *claimStore) MarkEnrollmentDelivered(ctx context.Context, id int64, now time.Time) error {
	if err := s.enrollGoldenFake.MarkEnrollmentDelivered(ctx, id, now); err != nil {
		return err
	}
	if s.state != "approved" {
		return domain.ErrNotFound
	}
	s.state = "delivered"
	return nil
}

func (s *claimStore) BringMachineBack(ctx context.Context, id int64, now time.Time) error {
	if s.state == "approved" {
		s.state = "expired"
	}
	return s.enrollGoldenFake.BringMachineBack(ctx, id, now)
}

// claimService serves one approved enrollment onto an already known machine.
func claimService() (*EnrollmentService, *claimStore) {
	owner, granted := int64(2), goldenNow
	fake := &enrollGoldenFake{
		fail:    map[string]error{},
		machine: domain.Machine{ID: 20, Name: "devbox", Kind: "machine"},
		enr: domain.Enrollment{ID: 7, State: "approved", OwnerUserID: &owner, MachineName: "devbox", Kind: "machine",
			ReplaceActive: true, DecidedAt: &granted, ExpiresAt: goldenNow.Add(time.Minute)},
	}
	store := &claimStore{enrollGoldenFake: fake, state: "approved"}
	svc := fake.service()
	svc.stores.Enrollments, svc.stores.Lifecycle = store, store
	return svc, store
}

func TestExchangeTokenBringsARetiredMachineBack(t *testing.T) {
	t.Parallel()
	svc, store := claimService()
	retired := goldenNow.Add(-time.Hour)
	store.back.RetiredAt = &retired

	res, err := svc.ExchangeToken(context.Background(), "device")
	if err != nil || res.Token == "" {
		t.Fatalf("exchange = %+v, %v", res, err)
	}
	if store.state != "delivered" {
		t.Fatalf("enrollment state = %s, want delivered", store.state)
	}
}

// Both calls read the enrollment as approved, as two simultaneous requests do.
func TestExchangeTokenDeliversOnlyOnce(t *testing.T) {
	t.Parallel()
	svc, fake := claimService()
	fake.hasActive = true

	first, err := svc.ExchangeToken(context.Background(), "device")
	if err != nil || first.Token == "" {
		t.Fatalf("first exchange = %+v, %v", first, err)
	}
	fake.calls = nil
	second, err := svc.ExchangeToken(context.Background(), "device")

	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.HTTPStatus() != 409 || ref.Code != apiv3.CodeCodeUsed {
		t.Fatalf("second exchange error = %v, want 409 %s", err, apiv3.CodeCodeUsed)
	}
	if second != (ExchangeTokenResult{}) {
		t.Fatalf("second exchange returned %+v", second)
	}
	if !slices.Contains(fake.calls, "tx.rollback") || slices.Contains(fake.calls, "tx.commit") {
		t.Fatalf("the second delivery was not rolled back: %v", fake.calls)
	}
}
