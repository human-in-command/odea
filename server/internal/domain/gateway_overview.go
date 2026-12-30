package domain

import (
	"cmp"
	"slices"
	"time"
)

type ManagedGateway struct {
	GatewayRecord
	ThreadSubject string
}

func GatewayLetsGuestIn(state GatewayState) bool {
	return state == GatewayStateActive || state == GatewayStateToActivate
}

func SortManagedGateways(gateways []ManagedGateway, now time.Time) {
	slices.SortFunc(gateways, func(left, right ManagedGateway) int {
		leftOpen, rightOpen := GatewayLetsGuestIn(left.State(now)), GatewayLetsGuestIn(right.State(now))
		if leftOpen != rightOpen {
			if leftOpen {
				return -1
			}
			return 1
		}
		byEnd := left.ExpiresAt.Compare(right.ExpiresAt)
		if !leftOpen {
			byEnd = -byEnd
		}
		return cmp.Or(byEnd, cmp.Compare(left.ID, right.ID))
	})
}
