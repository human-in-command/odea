package shared

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func ActionChannel(machineID int64) string {
	return fmt.Sprintf("actions_machine_%d", machineID)
}

func ConnectorChannel(machineID int64) string {
	return fmt.Sprintf("connector_machine_%d", machineID)
}

func MachineDeliveryChannel(machineID int64) string {
	return fmt.Sprintf("machine_%d", machineID)
}

func PermissionChannel(requestID string) string {
	return "perm_" + SHA256Hex(requestID)[:24]
}

func PublishMachineWake(ctx context.Context, bus ports.EventBus, clock ports.Clock, machineID int64, live domain.LiveEvent) {
	if bus == nil || machineID <= 0 {
		return
	}
	event, err := ports.NewEvent(live, "", clock.Now().UTC())
	if err != nil {
		return
	}
	_ = bus.Publish(ctx, ActionChannel(machineID), event)
	_ = bus.Publish(ctx, ConnectorChannel(machineID), event)
}

func PublishUserEvent(ctx context.Context, bus ports.EventBus, clock ports.Clock, userID int64, live domain.LiveEvent) {
	if bus == nil {
		return
	}
	event, err := ports.NewEvent(live, "", clock.Now().UTC())
	if err != nil {
		return
	}
	if userID > 0 {
		event.Channel = fmt.Sprintf("user_%d", userID)
		_ = bus.Publish(ctx, event.Channel, event)
	}
}

func PublishThreadEvent(ctx context.Context, bus ports.EventBus, clock ports.Clock, threadID int64, live domain.LiveEvent) {
	if bus == nil || threadID <= 0 {
		return
	}
	event, err := ports.NewEvent(live, "", clock.Now().UTC())
	if err != nil {
		return
	}
	event.Channel = fmt.Sprintf("thread_%d", threadID)
	_ = bus.Publish(ctx, event.Channel, event)
}

func SessionPresences(ctx context.Context, store ports.PresenceStore, sessionIDs []int64) map[int64]ports.SessionPresence {
	if store == nil || len(sessionIDs) == 0 {
		return nil
	}
	pm, err := store.GetPresences(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return pm
}
