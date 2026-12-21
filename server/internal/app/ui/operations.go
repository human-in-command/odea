package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// StartReconnectResult describes a newly opened reconnect stream.
type StartReconnectResult struct {
	ID        string
	Tool      string
	Step      string
	ExpiresAt time.Time
}

// CompactActionResult describes an existing or newly created session compaction action.
type CompactActionResult struct {
	ID          int64
	Type        string
	State       string
	SessionID   int64
	Lane        *string
	Reason      *string
	HumanLine   *string
	Percentage  *int
	RequestedAt time.Time
	Created     bool
}

// ListThreadPermissionsSnapshot returns open permission requests and active session IDs for a thread.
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

// EnsureReconnectTable ensures the reconnect_streams table and expected columns exist.
func (s *Service) EnsureReconnectTable(ctx context.Context) error {
	return s.stores.ReconnectStreams.EnsureReconnectTable(ctx)
}

// StartReconnect validates machine ownership (when provided) and opens a reconnect stream.
func (s *Service) StartReconnect(ctx context.Context, actor domain.Actor, machineID *int64, cardID int64, tool string) (StartReconnectResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return StartReconnectResult{}, err
	}
	tool = strings.TrimSpace(tool)
	if err := s.stores.ReconnectStreams.EnsureReconnectTable(ctx); err != nil {
		return StartReconnectResult{}, err
	}
	if machineID != nil {
		owned, err := s.stores.ReconnectStreams.OwnedActiveMachineExists(ctx, *machineID, userID)
		if err != nil {
			return StartReconnectResult{}, err
		}
		if !owned {
			return StartReconnectResult{}, domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Verify the machine identifier.")
		}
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

// GetReconnect returns the current state of an owned reconnect stream.
func (s *Service) GetReconnect(ctx context.Context, actor domain.Actor, streamID string) (uiports.ReconnectStreamView, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.ReconnectStreamView{}, err
	}
	streamID = strings.TrimSpace(streamID)
	if err := s.stores.ReconnectStreams.EnsureReconnectTable(ctx); err != nil {
		return uiports.ReconnectStreamView{}, err
	}
	view, err := s.stores.ReconnectStreams.GetReconnectStream(ctx, streamID, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return uiports.ReconnectStreamView{}, domain.NotFound(apiv3.CodeNotFound, "Reconnect stream not found.", "Verify stream_id.")
	}
	if err != nil {
		return uiports.ReconnectStreamView{}, err
	}
	return view, nil
}

type compactActionPayload struct {
	reasonVal  string
	humanLine  string
	pct        *int
	paramsJSON []byte
}

func buildCompactActionPayload(sess uiports.CompactSessionRow, rawReason string) (compactActionPayload, error) {
	nameVal := sess.Code
	if sess.Role != nil && strings.TrimSpace(*sess.Role) != "" {
		nameVal = strings.TrimSpace(*sess.Role)
	} else if nameVal == "" {
		nameVal = sess.AgentName
	}
	var pct *int
	humanLine := fmt.Sprintf("Compaction requested for session %s: type /compact in the session.", nameVal)
	if sess.ContextUsed != nil && sess.ContextMax != nil && *sess.ContextMax > 0 {
		p := (*sess.ContextUsed * 100) / *sess.ContextMax
		pct = &p
		humanLine = fmt.Sprintf("Session %s is approaching %d%% of its context: type /compact in the session.", nameVal, p)
	}
	reasonVal := strings.TrimSpace(rawReason)
	if reasonVal == "" {
		reasonVal = "manual compaction requested"
	}
	paramsJSON, err := json.Marshal(struct {
		Lane       string `json:"lane"`
		Reason     string `json:"reason"`
		HumanLine  string `json:"human_line"`
		Percentage *int   `json:"percentage"`
	}{
		Lane:       "human",
		Reason:     reasonVal,
		HumanLine:  humanLine,
		Percentage: pct,
	})
	if err != nil {
		return compactActionPayload{}, fmt.Errorf("marshal compact action parameters: %w", err)
	}
	return compactActionPayload{
		reasonVal:  reasonVal,
		humanLine:  humanLine,
		pct:        pct,
		paramsJSON: paramsJSON,
	}, nil
}

// RequestSessionCompact idempotently returns an open compaction action or creates a new one.
func (s *Service) RequestSessionCompact(ctx context.Context, actor domain.Actor, sessionID int64, threadID *int64, rawReason string) (CompactActionResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return CompactActionResult{}, err
	}
	if sessionID <= 0 {
		return CompactActionResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid session_id.", "Pass a numeric session ID.")
	}
	sess, err := s.stores.SessionCompact.GetSessionForCompact(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !actor.CanAdmin() && sess.OwnerUserID > 0 && sess.OwnerUserID != userID) {
		return CompactActionResult{}, domain.NotFound(apiv3.CodeUnknownSession, fmt.Sprintf("Unknown session %d.", sessionID), "Verify the session identifier.")
	}
	if err != nil {
		return CompactActionResult{}, err
	}
	if sess.EndedAt != nil {
		return CompactActionResult{}, domain.Conflict(apiv3.CodeSessionEnded, fmt.Sprintf("Session %d has already ended.", sessionID), "Only open sessions can be compacted.")
	}
	existing, err := s.stores.SessionCompact.FindOpenCompactAction(ctx, sessionID)
	if err != nil {
		return CompactActionResult{}, err
	}
	if existing != nil {
		var p struct {
			Lane       *string `json:"lane"`
			Reason     *string `json:"reason"`
			HumanLine  *string `json:"human_line"`
			Percentage *int    `json:"percentage"`
		}
		if len(existing.Parameters) > 0 {
			_ = json.Unmarshal(existing.Parameters, &p)
		}
		return CompactActionResult{
			ID:          existing.ID,
			Type:        existing.Type,
			State:       existing.State,
			SessionID:   sessionID,
			Lane:        p.Lane,
			Reason:      p.Reason,
			HumanLine:   p.HumanLine,
			Percentage:  p.Percentage,
			RequestedAt: existing.RequestedAt.UTC(),
			Created:     false,
		}, nil
	}
	payload, err := buildCompactActionPayload(sess, rawReason)
	if err != nil {
		return CompactActionResult{}, err
	}
	now := s.clock.Now().UTC()
	reqHandle := actor.Handle()
	if reqHandle == "" {
		reqHandle = "operator"
	}
	actID, err := s.stores.SessionCompact.CreateCompactAction(ctx, uiports.CreateCompactActionParams{
		ActionType:      domain.ActionTypeSessionCompact,
		SessionID:       sessionID,
		OriginThreadID:  threadID,
		RequesterHandle: reqHandle,
		Parameters:      payload.paramsJSON,
		RequestedAt:     now,
	})
	if err != nil {
		return CompactActionResult{}, err
	}
	laneVal := "human"
	return CompactActionResult{
		ID:          actID,
		Type:        domain.ActionTypeSessionCompact,
		State:       "requested",
		SessionID:   sessionID,
		Lane:        &laneVal,
		Reason:      &payload.reasonVal,
		HumanLine:   &payload.humanLine,
		Percentage:  payload.pct,
		RequestedAt: now,
		Created:     true,
	}, nil
}
