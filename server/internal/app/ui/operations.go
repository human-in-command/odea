package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type StartReconnectResult struct {
	ID        string
	Tool      string
	Step      string
	ExpiresAt time.Time
}

func (s *Service) ListThreadPermissionsSnapshot(ctx context.Context, actor domain.Actor, threadID int64) ([]uiports.ThreadPermissionRow, map[int64]struct{}, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, nil, err
	}
	now := s.clock.Now().UTC()
	rows, err := s.stores.ThreadPermissions.ListOpenThreadPermissions(ctx, threadID, userID, now)
	if err != nil {
		return nil, nil, err
	}
	inThread, err := s.stores.ThreadPermissions.ListOpenThreadSessionIDs(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}
	return rows, inThread, nil
}

func (s *Service) StartReconnect(ctx context.Context, actor domain.Actor, machineID *int64, cardID int64, tool string) (StartReconnectResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return StartReconnectResult{}, err
	}
	tool = strings.TrimSpace(tool)
	if machineID != nil {
		owned, err := s.stores.ReconnectStreams.OwnedActiveMachineExists(ctx, *machineID, userID)
		if err != nil {
			return StartReconnectResult{}, err
		}
		if !owned {
			return StartReconnectResult{}, domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Verify the machine identifier.")
		}
	}
	if tool == "" {
		return StartReconnectResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Field 'card' must match '<machine_id>:<tool>'.", "Provide a valid disconnection card identifier.")
	}
	if !domain.IsReconnectableTool(tool) {
		return StartReconnectResult{}, domain.Conflict(
			apiv3.RefusalCode("reconnect_unavailable"),
			fmt.Sprintf("Tool %q does not support remote reconnection.", tool),
			"Reconnect the tool directly on the host.",
		)
	}
	var rnd [12]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return StartReconnectResult{}, fmt.Errorf("generate reconnect stream id: %w", err)
	}
	streamID := "rc-" + hex.EncodeToString(rnd[:])
	now := s.clock.Now().UTC()
	expiresAt := now.Add(15 * time.Minute)
	if err := s.stores.ReconnectStreams.CreateReconnectStream(ctx, uiports.CreateReconnectStreamParams{
		ID:          streamID,
		OwnerUserID: userID,
		MachineID:   machineID,
		CardID:      cardID,
		Tool:        tool,
		Now:         now,
		ExpiresAt:   expiresAt,
	}); err != nil {
		return StartReconnectResult{}, err
	}
	return StartReconnectResult{
		ID:        streamID,
		Tool:      tool,
		Step:      "request",
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) GetReconnect(ctx context.Context, actor domain.Actor, streamID string) (uiports.ReconnectStreamView, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.ReconnectStreamView{}, err
	}
	streamID = strings.TrimSpace(streamID)
	view, err := s.stores.ReconnectStreams.GetReconnectStream(ctx, streamID, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return uiports.ReconnectStreamView{}, domain.NotFound(apiv3.CodeNotFound, "Reconnect stream not found.", "Verify stream_id.")
	}
	if err != nil {
		return uiports.ReconnectStreamView{}, err
	}
	return view, nil
}
