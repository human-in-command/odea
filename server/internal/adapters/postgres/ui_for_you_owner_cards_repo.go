package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouOwnerCardRepository = (*UIRepo)(nil)

const forYouOwnerCardsSQL = `
	SELECT
		(SELECT COALESCE(jsonb_agg(to_jsonb(session_end) ORDER BY session_end."RequestID"), '[]') FROM (
				SELECT tr.id AS "RequestID", tr.state AS "RequestState", tr.reason AS "Reason", tr.content_key_id AS "ReasonKeyID", tr.created_at AS "RequestedAt",
				       s.id AS "SessionID", s.code AS "SessionCode", s.role AS "SessionRole", s.adapter AS "Adapter", a.agent_type AS "AgentType",
				       COALESCE(a.repo, '') AS "Repo", m.name AS "Machine", s.last_seen_at AS "LastSeenAt",
				       COALESCE(ra.name || '@' || rm.name, '') AS "RequesterHandle", COALESCE(step.state, '') AS "ConnectorStep"
				FROM session_termination_requests tr
				JOIN sessions s ON s.id = tr.target_session_id
				JOIN agents a ON a.id = s.agent_id
				JOIN machines m ON m.id = a.machine_id
				LEFT JOIN sessions rs ON rs.id = tr.requester_session_id
				LEFT JOIN agents ra ON ra.id = rs.agent_id
				LEFT JOIN machines rm ON rm.id = ra.machine_id
				LEFT JOIN LATERAL (
					SELECT ac.state
					FROM actions ac
					WHERE ac.target_session_id = s.id AND ac.type = $3
					  AND tr.state = 'approved' AND tr.closed_at IS NOT NULL AND ac.requested_at >= tr.closed_at
					ORDER BY ac.id DESC
					LIMIT 1
				) step ON TRUE
				WHERE tr.owner_user_id = $1
				  AND tr.state IN ('pending', 'approved')
				  AND s.ended_at IS NULL
				ORDER BY tr.id
				LIMIT 50
		) session_end),
		(SELECT COALESCE(jsonb_agg(to_jsonb(approval) ORDER BY approval."ExpiresAt", approval."SecretID"), '[]') FROM (
				SELECT ap.secret_id AS "SecretID", sec.thread_id AS "ThreadID", t.subject AS "ThreadSubject", t.content_key_id AS "SubjectKeyID",
				       sec.note AS "Label", sec.content_key_id AS "LabelKeyID",
				       sa.name || COALESCE('@' || sm.name, '') AS "SenderHandle", sender.code AS "SenderSessionCode", sender.role AS "SenderRole",
				       recipient.id AS "RecipientSessionID", ra.name || COALESCE('@' || rm.name, '') AS "RecipientHandle",
				       recipient.adapter AS "RecipientAdapter", ra.agent_type AS "RecipientAgentType",
				       COALESCE(owner.id, 0) AS "RecipientOwnerID", COALESCE(NULLIF(owner.display_name, ''), owner.login, '') AS "RecipientOwner",
				       ARRAY(
				           SELECT tm.name FROM availabilities av JOIN teams tm ON tm.id = av.team_id
				           WHERE av.liaison_session_id = recipient.id AND av.revoked_at IS NULL
				             AND (av.expires_at IS NULL OR av.expires_at > $2)
				           ORDER BY tm.name
				       ) AS "RecipientTeams",
				       ap.created_at AS "RequestedAt", sec.expires_at AS "ExpiresAt"
				FROM secret_share_approvals ap
				JOIN secrets sec ON sec.id = ap.secret_id
				JOIN threads t ON t.id = sec.thread_id
				JOIN sessions sender ON sender.id = ap.sender_session_id
				JOIN agents sa ON sa.id = sender.agent_id
				LEFT JOIN machines sm ON sm.id = sa.machine_id
				JOIN sessions recipient ON recipient.id = ap.recipient_session_id
				JOIN agents ra ON ra.id = recipient.agent_id
				LEFT JOIN machines rm ON rm.id = ra.machine_id
				LEFT JOIN users owner ON owner.id = COALESCE(ra.user_id, rm.owner_user_id)
				WHERE ap.owner_user_id = $1
				  AND ap.state = 'pending'
				  AND sec.expires_at > $2
				  AND recipient.ended_at IS NULL
				ORDER BY sec.expires_at, ap.secret_id
				LIMIT 50
		) approval),
		(SELECT COALESCE(jsonb_agg(to_jsonb(entrustment) ORDER BY entrustment."RequestID"), '[]') FROM (
				SELECT e.id AS "RequestID", e.state AS "RequestState", ta.label AS "Label", ta.provider AS "Provider",
				       COALESCE(m.name, '') AS "Machine", e.stops_tools AS "StopsTools",
				       e.tool_account_id AS "ToolAccountID", e.change AS "Setting",
				       COALESCE(e.value_before, '') AS "ValueBefore", COALESCE(e.value_asked, '') AS "Value",
				       msg.event_data AS "EventData", msg.content_key_id AS "EventKeyID",
				       COALESCE(ra.name || '@' || rm.name, '') AS "RequesterHandle", e.thread_id AS "ThreadID",
				       e.expires_at AS "ExpiresAt", e.created_at AS "RequestedAt"
				FROM credential_entrustments e
				JOIN tool_accounts ta ON ta.id = e.tool_account_id
				LEFT JOIN machines m ON m.id = e.machine_id
				LEFT JOIN messages msg ON msg.id = e.message_id
				LEFT JOIN sessions rs ON rs.id = e.requester_session_id
				LEFT JOIN agents ra ON ra.id = rs.agent_id
				LEFT JOIN machines rm ON rm.id = ra.machine_id
				WHERE e.owner_user_id = $1 AND e.state IN ('pending', 'approved') AND e.expires_at > $2
				ORDER BY e.id
				LIMIT 50
		) entrustment)
`

type storedForYouSubscriptionRequest struct {
	uiports.UIForYouSubscriptionRequestRow
	EventData  json.RawMessage
	EventKeyID *string
}

type storedForYouSessionEnd struct {
	uiports.UIForYouSessionEndRow
	ReasonKeyID *string
}

type storedForYouSecretApproval struct {
	uiports.UIForYouSecretApprovalRow
	SubjectKeyID *string
	Label        *string
	LabelKeyID   *string
}

func (u *UIRepo) ListForYouOwnerCards(ctx context.Context, ownerUserID int64, now time.Time) ([]uiports.UIForYouSessionEndRow, []uiports.UIForYouSecretApprovalRow, []uiports.UIForYouSubscriptionRequestRow, error) {
	var endsJSON, approvalsJSON, entrustmentsJSON []byte
	if err := QuerierFromContext(ctx, u.pool).QueryRow(ctx, forYouOwnerCardsSQL, ownerUserID, now, domain.ActionTypeSessionTerminate).
		Scan(&endsJSON, &approvalsJSON, &entrustmentsJSON); err != nil {
		return nil, nil, nil, fmt.Errorf("list for you owner cards: %w", err)
	}
	sessionEnds, err := u.openForYouSessionEnds(ownerUserID, endsJSON)
	if err != nil {
		return nil, nil, nil, err
	}
	approvals, err := u.openForYouSecretApprovals(approvalsJSON)
	if err != nil {
		return nil, nil, nil, err
	}
	entrustments, err := u.openForYouSubscriptionRequests(entrustmentsJSON)
	if err != nil {
		return nil, nil, nil, err
	}
	return sessionEnds, approvals, entrustments, nil
}

func (u *UIRepo) openForYouSubscriptionRequests(encoded []byte) ([]uiports.UIForYouSubscriptionRequestRow, error) {
	var stored []storedForYouSubscriptionRequest
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, fmt.Errorf("decode for you subscription requests: %w", err)
	}
	out := make([]uiports.UIForYouSubscriptionRequestRow, 0, len(stored))
	for _, item := range stored {
		row := item.UIForYouSubscriptionRequestRow
		if row.ThreadID != nil && len(item.EventData) > 0 && string(item.EventData) != "null" {
			plain, err := u.crypto.openMessageEventData(*row.ThreadID, item.EventKeyID, item.EventData)
			if err != nil {
				return nil, fmt.Errorf("open why of subscription request %d: %w", row.RequestID, err)
			}
			var said struct {
				Why string `json:"why"`
			}
			if err := json.Unmarshal(plain, &said); err != nil {
				return nil, fmt.Errorf("decode why of subscription request %d: %w", row.RequestID, err)
			}
			row.Why = said.Why
		}
		out = append(out, row)
	}
	return out, nil
}

func (u *UIRepo) openForYouSessionEnds(ownerUserID int64, encoded []byte) ([]uiports.UIForYouSessionEndRow, error) {
	var stored []storedForYouSessionEnd
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, fmt.Errorf("decode for you session ends: %w", err)
	}
	out := make([]uiports.UIForYouSessionEndRow, 0, len(stored))
	for _, item := range stored {
		row := item.UIForYouSessionEndRow
		reason, err := u.crypto.readContentText(domain.OwnerContentScope("session_termination_requests", "reason", ownerUserID), item.ReasonKeyID, row.Reason)
		if err != nil {
			return nil, fmt.Errorf("open session_termination_requests.reason %d: %w", row.RequestID, err)
		}
		row.Reason = reason
		out = append(out, row)
	}
	return out, nil
}

func (u *UIRepo) openForYouSecretApprovals(encoded []byte) ([]uiports.UIForYouSecretApprovalRow, error) {
	var stored []storedForYouSecretApproval
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, fmt.Errorf("decode for you secret approvals: %w", err)
	}
	out := make([]uiports.UIForYouSecretApprovalRow, 0, len(stored))
	for _, item := range stored {
		row := item.UIForYouSecretApprovalRow
		var err error
		if row.ThreadSubject, err = u.crypto.readThreadText(row.ThreadID, "subject", item.SubjectKeyID, row.ThreadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		if row.Label, err = u.crypto.readOptionalContentText(domain.ThreadContentScope("secrets", "note", row.ThreadID), item.LabelKeyID, item.Label); err != nil {
			return nil, fmt.Errorf("open secret %d note: %w", row.SecretID, err)
		}
		out = append(out, row)
	}
	return out, nil
}
