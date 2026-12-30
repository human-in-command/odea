package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

var _ orchestrationports.HandoffContextRepository = (*OrchestrationRepo)(nil)

// handoffDocDateLabel formats a document/deck date for the successor inventory
// ("02/01 15:04" UTC, like message time labels). Empty when unknown.
func handoffDocDateLabel(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("02/01 15:04")
}

// spawnContext is what a spawn action says of the lineage: the original role and
// brief, or else the handoff that leads to the predecessor.
type spawnContext struct {
	role, brief string
	handoffID   int
}

// decodeSpawnContext ignores a parameter of an unexpected type.
func decodeSpawnContext(raw []byte) (spawnContext, error) {
	var params struct {
		Brief         json.RawMessage `json:"brief"`
		HandoffID     json.RawMessage `json:"handoff_id"`
		OriginalBrief json.RawMessage `json:"original_brief"`
		OriginalRole  json.RawMessage `json:"original_role"`
		Role          json.RawMessage `json:"role"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return spawnContext{}, err
	}
	text := func(value json.RawMessage) string {
		var out string
		if json.Unmarshal(value, &out) != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	if role, brief := text(params.OriginalRole), text(params.OriginalBrief); role != "" || brief != "" {
		return spawnContext{role: role, brief: brief}, nil
	}
	if handoffID := jsonHandoffID(params.HandoffID); handoffID != 0 {
		return spawnContext{handoffID: handoffID}, nil
	}
	return spawnContext{role: text(params.Role), brief: text(params.Brief)}, nil
}

func jsonHandoffID(value json.RawMessage) int {
	var id float64
	if json.Unmarshal(value, &id) != nil {
		return 0
	}
	return int(id)
}

func decodeSpawnHandoffID(raw []byte) (int, error) {
	var params struct {
		HandoffID json.RawMessage `json:"handoff_id"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return 0, err
	}
	return jsonHandoffID(params.HandoffID), nil
}

// ResolveHandoffOriginalContext walks predecessor sessions to the first non-handoff spawn.
func (r *OrchestrationRepo) ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error) {
	q := QuerierFromContext(ctx, r.pool)
	for depth := 0; sessionID > 0 && depth < 100; depth++ {
		action, err := r.GetSessionLastSpawnAction(ctx, sessionID)
		if err != nil {
			return "", "", err
		}
		if action == nil || len(action.Parameters) == 0 {
			return "", "", nil
		}
		spawn, err := decodeSpawnContext(action.Parameters)
		if err != nil {
			return "", "", fmt.Errorf("decode spawn context for session %d: %w", sessionID, err)
		}
		if spawn.handoffID == 0 {
			return spawn.role, spawn.brief, nil
		}
		handoffID := spawn.handoffID
		if err := q.QueryRow(ctx, `SELECT session_id FROM handoffs WHERE id = $1`, handoffID).Scan(&sessionID); err != nil {
			return "", "", fmt.Errorf("resolve predecessor for handoff %d: %w", handoffID, err)
		}
	}
	return "", "", nil
}

type lineageHandoff struct {
	predecessorID int64
	ownerUserID   int64
	writtenByOdea bool
	note, keyID   *string
	notedAt       time.Time
}

func (r *OrchestrationRepo) lineageHandoffOf(ctx context.Context, sessionID int64) (*lineageHandoff, error) {
	action, err := r.GetSessionLastSpawnAction(ctx, sessionID)
	if err != nil || action == nil || len(action.Parameters) == 0 {
		return nil, err
	}
	handoffID, err := decodeSpawnHandoffID(action.Parameters)
	if err != nil {
		return nil, fmt.Errorf("decode spawn context for session %d: %w", sessionID, err)
	}
	if handoffID == 0 {
		return nil, nil
	}
	var hop lineageHandoff
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT h.session_id, `+handoffOwnerUserIDSQL("h")+`, h.credit_switch, h.handoff_note, h.content_key_id,
		       COALESCE(h.deposited_at, h.done_at, h.requested_at)
		FROM handoffs h
		WHERE h.id = $1
	`, handoffID).Scan(&hop.predecessorID, &hop.ownerUserID, &hop.writtenByOdea, &hop.note, &hop.keyID, &hop.notedAt); err != nil {
		return nil, fmt.Errorf("read lineage handoff %d: %w", handoffID, err)
	}
	return &hop, nil
}

func (r *OrchestrationRepo) ResolveHandoffLastKnownNote(ctx context.Context, sessionID int64) (string, time.Time, error) {
	seen := map[int64]bool{}
	for depth := 0; sessionID > 0 && depth < 100 && !seen[sessionID]; depth++ {
		seen[sessionID] = true
		hop, err := r.lineageHandoffOf(ctx, sessionID)
		if err != nil || hop == nil {
			return "", time.Time{}, err
		}
		sessionID = hop.predecessorID
		if hop.writtenByOdea {
			continue
		}
		note, err := r.crypto.openHandoffOptText(hop.ownerUserID, "handoff_note", hop.keyID, hop.note)
		if err != nil {
			return "", time.Time{}, err
		}
		if note != nil && domain.IsPredecessorHandoffNote(*note) {
			return strings.TrimSpace(*note), hop.notedAt, nil
		}
	}
	return "", time.Time{}, nil
}

func (r *WorkerRepo) ResolveHandoffLastKnownNote(ctx context.Context, sessionID int64) (string, time.Time, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).ResolveHandoffLastKnownNote(ctx, sessionID)
}

// ResolveHandoffOriginalContext delegates lineage lookup for rescue instructions.
func (r *WorkerRepo) ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).ResolveHandoffOriginalContext(ctx, sessionID)
}
