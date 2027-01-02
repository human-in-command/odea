package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type handedRequest struct {
	statusID int64
	session  int64
	address  string
}

func (r *CrewRepo) PassOnRequests(ctx context.Context, leave domain.SeatLeave, now time.Time) ([]domain.MovedRequest, error) {
	var passed []domain.MovedRequest
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		awaited, err := r.ListAwaitedRequests(txCtx, leave.CrewID)
		if err != nil {
			return err
		}
		if err := r.ForgetRequests(txCtx, leave.CrewID, leave.NoLongerAwaited(awaited)); err != nil || !leave.HasRequests(awaited) {
			return err
		}
		observations := StructureObservationRepo{pool: r.pool, crypto: r.crypto, levels: NewOrchestrationRepo(r.pool)}
		work, isWorking, err := observations.ReadCrewWork(txCtx, leave.CrewID, domain.AskedGesture{})
		if err != nil || !isWorking {
			return err
		}
		for _, move := range leave.Moves(work, awaited) {
			moved, hasMoved, err := r.MoveRequest(txCtx, move, now)
			if err != nil {
				return err
			}
			if hasMoved {
				if moved.IsHanded && moved.Receiver.Party == domain.PlanPartyOwner {
					if err := r.markSeatWake(txCtx, move.Request.StatusID, true); err != nil {
						return err
					}
				}
				passed = append(passed, moved)
			}
		}
		return nil
	})
	return passed, err
}

func (r *CrewRepo) MoveRequest(ctx context.Context, move domain.RequestMove, now time.Time) (domain.MovedRequest, bool, error) {
	var moved domain.MovedRequest
	isWaiting := false
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		var err error
		if isWaiting, err = r.lockAwaitedRequest(txCtx, move.Request); err != nil || !isWaiting {
			return err
		}
		moved, err = r.moveLockedRequest(txCtx, move, now)
		return err
	})
	return moved, isWaiting, err
}

func (r *CrewRepo) moveLockedRequest(ctx context.Context, asked domain.RequestMove, now time.Time) (domain.MovedRequest, error) {
	move, receiver, handed, err := r.handToFirstAble(ctx, asked, now)
	if err != nil {
		return domain.MovedRequest{}, err
	}
	if move.IsKeptByHolder(receiver) {
		return move.Moved(receiver, handed.address), r.saveRequestWait(ctx, move.Work.CrewID, move.Request.StatusID, move.Request.Wait)
	}
	isHanded := handed.statusID != 0 && !receiver.IsRequester
	if move.ClosesUnlessHanded(receiver) && !isHanded {
		return move.Moved(receiver, ""), r.closeUnanswered(ctx, move, now)
	}
	if receiver.Lineage != 0 && isHanded {
		move.Open[move.Request.Holder.Lineage]--
		move.Open[receiver.Lineage]++
	}
	moved := move.Moved(receiver, handed.address)
	moved.IsHanded = isHanded
	statusID, wait := handed.statusID, move.Request.Wait.PassedTo(receiver, now)
	if receiver.Party == domain.PlanPartyOwner && !isHanded {
		statusID, wait = move.Request.StatusID, move.WaitWithoutReceiver()
	}
	if err := r.saveRequestWait(ctx, move.Work.CrewID, statusID, wait); err != nil || handed.statusID == 0 {
		return moved, err
	}
	if receiver.Party == domain.PlanPartyOwner {
		if err := r.markSeatWake(ctx, statusID, false); err != nil {
			return moved, err
		}
	}
	return moved, r.tellMove(ctx, move, moved, handed, now)
}

func (r *CrewRepo) handToFirstAble(ctx context.Context, move domain.RequestMove, now time.Time) (domain.RequestMove, domain.RequestReceiver, handedRequest, error) {
	for {
		receiver := move.Receiver()
		if receiver.IsRequester || move.IsKeptByHolder(receiver) {
			return move, receiver, handedRequest{statusID: move.Request.StatusID, address: move.Request.Holder.Address}, nil
		}
		handed, err := r.handRequest(ctx, move, receiver, now)
		if err != nil || handed.statusID != 0 || receiver.Party != domain.PlanPartySeat {
			return move, receiver, handed, err
		}
		move = move.Without(receiver.Lineage)
	}
}

func (r *CrewRepo) closeUnanswered(ctx context.Context, move domain.RequestMove, now time.Time) error {
	querier, threadID := QuerierFromContext(ctx, r.pool), move.Request.Request.ThreadID
	hasOtherHolders := false
	err := querier.QueryRow(ctx, `
		UPDATE request_statuses rs SET closed_at = $2, closed_cause = $3 WHERE rs.id = $1
		RETURNING EXISTS (SELECT 1 FROM request_statuses other WHERE other.message_id = rs.message_id AND other.id <> rs.id AND other.closed_at IS NULL AND other.left_at IS NULL)
	`, move.Request.StatusID, now, string(domain.RequestClosedCauseSessionEnded)).Scan(&hasOtherHolders)
	if err != nil {
		return fmt.Errorf("close request status %d without an answer: %w", move.Request.StatusID, err)
	}
	if hasOtherHolders {
		return nil
	}
	var ownerUserID, teamID *int64
	if err := querier.QueryRow(ctx, `SELECT owner_user_id, team_id FROM threads WHERE id = $1`, threadID).Scan(&ownerUserID, &teamID); err != nil {
		return fmt.Errorf("read who owns thread %d: %w", threadID, err)
	}
	closed := move.Unanswered()
	event, eventData, err := domain.EncodeEventFields(closed)
	if err != nil {
		return fmt.Errorf("encode the end of request %d: %w", closed.RequestID, err)
	}
	if _, err = insertLaunchSystemMessage(ctx, querier, r.crypto, threadID, ownerUserID, teamID, closed.Line(), &event, event, eventData, now); err != nil || !move.CanTell(move.Request.Requester) {
		return err
	}
	return r.TellRelay(ctx, move.Request.Requester.Session, closed.LineToRequester(), now)
}

func (r *CrewRepo) handRequest(ctx context.Context, move domain.RequestMove, receiver domain.RequestReceiver, now time.Time) (handedRequest, error) {
	if receiver.Party != domain.PlanPartySeat {
		return r.handRequestToOwner(ctx, move)
	}
	querier := QuerierFromContext(ctx, r.pool)
	var handed handedRequest
	if err := querier.QueryRow(ctx, `
		SELECT s.id, a.name || '@' || m.name || '#' || s.code
		FROM session_lineages l
		JOIN sessions s ON s.id = l.current_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE l.id = $1
	`, receiver.Lineage).Scan(&handed.session, &handed.address); err != nil {
		return handed, fmt.Errorf("find the session of lineage %d: %w", receiver.Lineage, err)
	}
	messageID := move.Request.Request.MessageID
	passed, err := r.PassRequests(ctx, domain.SeatRequestPass{
		OwnerUserID: move.Work.Situation.Owner, MessageIDs: []int64{messageID},
		FromSessions: []int64{move.Request.Holder.Session}, ToSession: handed.session,
	}, now)
	if err != nil || len(passed) == 0 {
		return handed, err
	}
	if err := querier.QueryRow(ctx, `SELECT id FROM request_statuses WHERE message_id = $1 AND session_id = $2`, messageID, handed.session).Scan(&handed.statusID); err != nil {
		return handed, fmt.Errorf("find request %d at session %d: %w", messageID, handed.session, err)
	}
	return handed, nil
}

func (r *CrewRepo) handRequestToOwner(ctx context.Context, move domain.RequestMove) (handedRequest, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var handed handedRequest
	var human int64
	var login string
	err := querier.QueryRow(ctx, `
		WITH human AS (
			SELECT a.id, u.login FROM agents a JOIN users u ON u.id = a.user_id
			WHERE a.user_id = $2 AND a.agent_type = 'human' ORDER BY a.id LIMIT 1
		)
		UPDATE request_statuses rs
		SET agent_id = human.id, session_id = NULL, started_at = NULL, eta_minutes = NULL,
		    received_at = NULL, received_mode = NULL, received_session = NULL
		FROM human, messages m JOIN threads t ON t.id = m.thread_id
		WHERE rs.id = $1 AND m.id = rs.message_id AND `+openRequestRowSQL("m", "rs")+`
		  AND ((t.scope = 'personal' AND t.owner_user_id = $2)
		       OR EXISTS (SELECT 1 FROM thread_participants already WHERE already.thread_id = t.id AND already.agent_id = human.id))
		  AND NOT EXISTS (SELECT 1 FROM request_statuses mine WHERE mine.message_id = m.id AND mine.agent_id = human.id)
		RETURNING rs.id, human.id, human.login
	`, move.Request.StatusID, move.Work.Situation.Owner).Scan(&handed.statusID, &human, &login)
	if errors.Is(err, pgx.ErrNoRows) {
		return handed, nil
	}
	if err != nil {
		return handed, fmt.Errorf("pass request status %d to the owner: %w", move.Request.StatusID, err)
	}
	handed.address = domain.FormatHumanHandle(login)
	if _, err := querier.Exec(ctx, `UPDATE messages SET for_agent = $2, for_session = NULL WHERE id = $1 AND for_session = $3`,
		move.Request.Request.MessageID, human, move.Request.Holder.Session); err != nil {
		return handed, fmt.Errorf("address request %d to the owner: %w", move.Request.Request.MessageID, err)
	}
	return handed, nil
}

func (r *CrewRepo) tellMove(ctx context.Context, move domain.RequestMove, moved domain.MovedRequest, handed handedRequest, now time.Time) error {
	if handed.session != 0 {
		if err := r.TellRelay(ctx, handed.session, moved.LineToReceiver(), now); err != nil {
			return err
		}
	}
	if move.CanTell(move.Request.Requester) {
		if err := r.TellRelay(ctx, move.Request.Requester.Session, moved.LineToRequester(), now); err != nil {
			return err
		}
	}
	if moved.Receiver.IsRequester || moved.Cause == domain.RequestMoveSessionEnded || moved.Cause == domain.RequestMoveCrewRemoved {
		return nil
	}
	return r.TellRelay(ctx, move.Request.Holder.Session, moved.LineToFormerHolder(), now)
}
