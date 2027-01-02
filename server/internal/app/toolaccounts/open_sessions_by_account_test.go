package toolaccounts

import (
	"context"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type countingOpenSessionsQuotasRepo struct {
	toolaccountsports.QuotaArbitrationRepository
	listCalls  int
	countCalls int
	counts     map[int64]int
}

func (r *countingOpenSessionsQuotasRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	r.listCalls++
	return nil, nil
}

func (r *countingOpenSessionsQuotasRepo) CountOpenSessionsByAccount(context.Context, int64) (map[int64]int, error) {
	r.countCalls++
	return r.counts, nil
}

func TestOpenSessionsByAccountUsesCountQueryWithoutArbitrationScan(t *testing.T) {
	t.Parallel()
	want := map[int64]int{11: 2, 12: 1}
	repo := &countingOpenSessionsQuotasRepo{counts: want}
	svc := NewService(nil, Stores{Quotas: repo}, nil, nil, nil, nil)

	got, err := svc.OpenSessionsByAccount(context.Background(), 7)
	if err != nil {
		t.Fatalf("OpenSessionsByAccount: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %v, want %v", got, want)
	}
	if repo.countCalls != 1 {
		t.Fatalf("CountOpenSessionsByAccount calls = %d, want 1", repo.countCalls)
	}
	if repo.listCalls != 0 {
		t.Fatalf("ListOpenSessionsForArbitration calls = %d, want 0", repo.listCalls)
	}
}
