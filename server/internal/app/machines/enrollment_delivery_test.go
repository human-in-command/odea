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

// oneDeliveryStore simulates a store whose delivery claim succeeds once: the
// second one finds no approved enrollment to update.
type oneDeliveryStore struct {
	*enrollGoldenFake
	delivered bool
}

func (s *oneDeliveryStore) MarkEnrollmentDelivered(ctx context.Context, id int64, now time.Time) error {
	if err := s.enrollGoldenFake.MarkEnrollmentDelivered(ctx, id, now); err != nil {
		return err
	}
	if s.delivered {
		return domain.ErrNotFound
	}
	s.delivered = true
	return nil
}

// Both calls read the enrollment as approved, as two simultaneous requests do.
func TestExchangeTokenDeliversOnlyOnce(t *testing.T) {
	t.Parallel()
	owner := int64(2)
	fake := &enrollGoldenFake{
		fail:      map[string]error{},
		hasActive: true,
		machine:   domain.Machine{ID: 20, Name: "devbox", Kind: "machine"},
		enr: domain.Enrollment{ID: 7, State: "approved", OwnerUserID: &owner, MachineName: "devbox", Kind: "machine",
			ReplaceActive: true, ExpiresAt: goldenNow.Add(time.Minute)},
	}
	store := &oneDeliveryStore{enrollGoldenFake: fake}
	svc := fake.service()
	svc.stores.Enrollments = store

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
