package httpx

import (
	"time"

	"odea/server/internal/domain"
)

const (
	gatewayActiveWindow = 120 * time.Second
	gatewaySilentWindow = 15 * time.Minute
)

// UIGatewayPresence is the public presence object of a code gateway (guest):
// all four keys are always on the wire, the nullable ones as null.
type UIGatewayPresence struct {
	State    domain.GatewayPresenceState `json:"state"`
	SinceS   *int64                      `json:"since_s"`
	PaceS    *int64                      `json:"pace_s"`
	ReadUpto int64                       `json:"read_up_to"`
}

// BuildGatewayPresence computes the gateway presence summary from call timestamps.
func BuildGatewayPresence(seenAt, prevCallAt *time.Time, readUpto int64, now time.Time) *UIGatewayPresence {
	if seenAt == nil {
		return &UIGatewayPresence{State: "never", ReadUpto: readUpto}
	}
	sinceDur := now.Sub(*seenAt)
	if sinceDur < 0 {
		sinceDur = 0
	}
	sinceS := int64((sinceDur + time.Second/2) / time.Second)
	var paceS *int64
	if prevCallAt != nil {
		paceDur := seenAt.Sub(*prevCallAt)
		if paceDur < 0 {
			paceDur = 0
		}
		p := int64((paceDur + time.Second/2) / time.Second)
		paceS = &p
	}
	state := domain.GatewayPresenceStateSilent
	switch {
	case sinceDur < gatewayActiveWindow:
		state = domain.GatewayPresenceStateActive
	case sinceDur < gatewaySilentWindow:
		state = domain.GatewayPresenceStateSeen
	}
	return &UIGatewayPresence{
		State:    state,
		SinceS:   &sinceS,
		PaceS:    paceS,
		ReadUpto: readUpto,
	}
}
