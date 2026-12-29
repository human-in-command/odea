package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

type deliveryRequestTargetRow struct {
	messageID   int64
	agentID     int64
	sessionID   *int64
	name        string
	machine     string
	agentType   string
	sessionCode string
	ownerUserID int64
	ownerName   string
	external    bool
}

func attachDeliveryRequestTargets(ctx context.Context, q Querier, recipientOwnerID int64, items []domain.DeliveryItem) error {
	var msgIDs []int64
	for _, it := range items {
		if it.Kind == "message" && it.IsRequest && it.MessageID > 0 {
			msgIDs = append(msgIDs, it.MessageID)
		}
	}
	if len(msgIDs) == 0 {
		return nil
	}

	targetRows, foreignAgentIDs, sessionByAgent, err := loadDeliveryRequestTargetRows(ctx, q, recipientOwnerID, msgIDs)
	if err != nil || len(targetRows) == 0 {
		return err
	}

	var pubNames map[int64]domain.PublicAgentName
	if len(foreignAgentIDs) > 0 {
		pubNames = resolvePublicAgentNames(ctx, q, foreignAgentIDs, sessionByAgent)
	}

	targetsByMsg := buildDeliveryRequestTargetsByMsg(targetRows, pubNames)
	for i := range items {
		if items[i].Kind == "message" && items[i].IsRequest {
			if targets := targetsByMsg[items[i].MessageID]; len(targets) > 0 {
				items[i].RequestTargets = targets
			}
		}
	}
	return nil
}

func loadDeliveryRequestTargetRows(
	ctx context.Context,
	q Querier,
	recipientOwnerID int64,
	msgIDs []int64,
) ([]deliveryRequestTargetRow, []int64, map[int64]int64, error) {
	rows, err := q.Query(ctx, `
		SELECT rs.message_id, rs.agent_id, rs.session_id,
		       COALESCE(a.name, ''), COALESCE(m.name, ''), COALESCE(a.agent_type, ''),
		       COALESCE(s.code, ''),
		       COALESCE(a.user_id, m.owner_user_id, 0),
		       COALESCE(NULLIF(u.display_name, ''), u.login, '')
		FROM request_statuses rs
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, m.owner_user_id)
		LEFT JOIN sessions s ON s.id = rs.session_id
		WHERE rs.message_id = ANY($1::bigint[])
		ORDER BY rs.message_id ASC, rs.id ASC
	`, msgIDs)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fetch request targets: %w", err)
	}
	defer rows.Close()

	var targetRows []deliveryRequestTargetRow
	var foreignAgentIDs []int64
	sessionByAgent := make(map[int64]int64)
	for rows.Next() {
		var r deliveryRequestTargetRow
		if err := rows.Scan(
			&r.messageID, &r.agentID, &r.sessionID,
			&r.name, &r.machine, &r.agentType,
			&r.sessionCode, &r.ownerUserID, &r.ownerName,
		); err != nil {
			return nil, nil, nil, fmt.Errorf("scan request target: %w", err)
		}
		r.external = recipientOwnerID == 0 || (r.ownerUserID > 0 && r.ownerUserID != recipientOwnerID)
		if r.external && !domain.IsHumanAgentType(r.agentType) && !domain.IsGuestAgentType(r.agentType) {
			foreignAgentIDs = append(foreignAgentIDs, r.agentID)
			if r.sessionID != nil && *r.sessionID > 0 {
				sessionByAgent[r.agentID] = *r.sessionID
			}
		}
		targetRows = append(targetRows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	return targetRows, foreignAgentIDs, sessionByAgent, nil
}

func buildDeliveryRequestTargetsByMsg(
	targetRows []deliveryRequestTargetRow,
	pubNames map[int64]domain.PublicAgentName,
) map[int64][]string {
	targetsByMsg := make(map[int64][]string)
	seenByMsg := make(map[int64]map[string]struct{})
	for _, r := range targetRows {
		pubName := ""
		ownerName := r.ownerName
		if pn, ok := pubNames[r.agentID]; ok {
			pubName = pn.Name
			if ownerName == "" {
				ownerName = pn.Owner
			}
		}
		label := domain.FormatDeliveryRequestTarget(
			r.name, r.machine, r.agentType, r.sessionCode, ownerName, pubName, r.external,
		)
		if label == "" {
			continue
		}
		seen := seenByMsg[r.messageID]
		if seen == nil {
			seen = make(map[string]struct{})
			seenByMsg[r.messageID] = seen
		}
		if _, dup := seen[label]; dup {
			continue
		}
		seen[label] = struct{}{}
		targetsByMsg[r.messageID] = append(targetsByMsg[r.messageID], label)
	}
	return targetsByMsg
}
