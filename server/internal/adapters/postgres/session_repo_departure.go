package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func readEndedSessionSuccession(ctx context.Context, querier Querier, sessionID int64) (int64, bool, error) {
	var (
		lineageID  int64
		handedOver bool
	)
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(s.lineage_id, 0),
		       EXISTS (
		           SELECT 1 FROM handoffs h
		           WHERE h.session_id = s.id
		             AND h.state = 'done'
		             AND h.successor_session_id IS NOT NULL
		       )
		FROM sessions s
		WHERE s.id = $1
	`, sessionID).Scan(&lineageID, &handedOver); err != nil {
		return 0, false, fmt.Errorf("read succession state for ended session %d: %w", sessionID, err)
	}
	return lineageID, handedOver, nil
}

func toSessionThreadPresences(remaining []endedSessionParticipantRow) []domain.SessionThreadPresence {
	out := make([]domain.SessionThreadPresence, 0, len(remaining))
	for _, row := range remaining {
		var sessionID int64
		if row.sessionID != nil {
			sessionID = *row.sessionID
		}
		out = append(out, domain.SessionThreadPresence{
			SessionID:       sessionID,
			AgentID:         row.agentID,
			LineageID:       row.lineageID,
			Active:          row.sessionActive,
			DirectSuccessor: row.directSuccessor,
		})
	}
	return out
}

func findRemainingParticipantBySession(remaining []endedSessionParticipantRow, sessionID int64) (endedSessionParticipantRow, bool) {
	for _, row := range remaining {
		if row.sessionID != nil && *row.sessionID == sessionID {
			return row, true
		}
	}
	return endedSessionParticipantRow{}, false
}

func transferEndedSessionCreatorTo(ctx context.Context, querier Querier, threadID int64, succ endedSessionParticipantRow) (string, error) {
	if _, err := querier.Exec(ctx, `
		UPDATE threads
		SET created_by = $2, created_session = $3
		WHERE id = $1
	`, threadID, succ.agentID, succ.sessionID); err != nil {
		return "", fmt.Errorf("transfer creator on thread %d: %w", threadID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants
		SET role = 'creator'
		WHERE id = $1
	`, succ.id); err != nil {
		return "", fmt.Errorf("promote successor participant %d on thread %d: %w", succ.id, threadID, err)
	}
	return endedSessionSuccessorLabel(succ), nil
}

func transferEndedSessionMandateTo(ctx context.Context, querier Querier, threadID, agentID, sessionID int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE threads
		SET mandate_holder = $2,
		    mandate_session = $3
		WHERE id = $1
	`, threadID, agentID, sessionID); err != nil {
		return fmt.Errorf("transfer mandate on thread %d to session %d: %w", threadID, sessionID, err)
	}
	return nil
}

func finishSupersededSessionDeparture(
	ctx context.Context,
	querier Querier,
	threadID, sessionID int64,
	remaining []endedSessionParticipantRow,
	outcome domain.SessionDepartureOutcome,
	now time.Time,
) error {
	if outcome.TransferCreatorToSuccessor {
		if succRow, ok := findRemainingParticipantBySession(remaining, outcome.SuccessorSessionID); ok {
			if _, err := transferEndedSessionCreatorTo(ctx, querier, threadID, succRow); err != nil {
				return err
			}
		}
	}
	if outcome.TransferMandateToSuccessor {
		if err := transferEndedSessionMandateTo(ctx, querier, threadID, outcome.SuccessorAgentID, outcome.SuccessorSessionID); err != nil {
			return err
		}
	}
	return removeEndedSessionParticipant(ctx, querier, threadID, sessionID, now)
}

func filterUnsupersededExpiredThreads(
	ctx context.Context,
	querier Querier,
	threadIDs []int64,
	sessionID, lineageID int64,
	handedOver bool,
) ([]int64, error) {
	if !handedOver || len(threadIDs) == 0 {
		return threadIDs, nil
	}
	unsuperseded := make([]int64, 0, len(threadIDs))
	for _, threadID := range threadIDs {
		remaining, err := listRemainingThreadParticipants(ctx, querier, threadID, sessionID)
		if err != nil {
			return nil, err
		}
		succ, hasSucc := domain.FindActiveHandoffSuccessorInThread(sessionID, lineageID, handedOver, toSessionThreadPresences(remaining))
		if !hasSucc {
			unsuperseded = append(unsuperseded, threadID)
			continue
		}
		if _, err := querier.Exec(ctx, `
			UPDATE threads
			SET mandate_holder = $2,
			    mandate_session = $3
			WHERE id = $1 AND mandate_session = $4
		`, threadID, succ.AgentID, succ.SessionID, sessionID); err != nil {
			return nil, fmt.Errorf("transfer mandate on thread %d for expired session %d: %w", threadID, sessionID, err)
		}
	}
	return unsuperseded, nil
}
