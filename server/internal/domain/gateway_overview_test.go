package domain

import (
	"slices"
	"testing"
	"time"
)

func TestSortManagedGateways(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	past := now.Add(-day)
	access := func(id int64, end time.Duration, activated, revoked *time.Time) ManagedGateway {
		return ManagedGateway{GatewayRecord: GatewayRecord{ID: id, ExpiresAt: now.Add(end), ActivatedAt: activated, RevokedAt: revoked}}
	}
	gateways := []ManagedGateway{
		access(1, 30*day, &past, &past),
		access(2, 7*day, &past, nil),
		access(3, -5*day, &past, nil),
		access(4, 2*day, nil, nil),
		access(5, -day, nil, nil),
		access(6, 7*day, &past, nil),
	}
	SortManagedGateways(gateways, now)
	order := make([]int64, 0, len(gateways))
	for _, gateway := range gateways {
		order = append(order, gateway.ID)
	}
	if want := []int64{4, 2, 6, 1, 5, 3}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}
