package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

type StructureObservationRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
	levels *OrchestrationRepo
}

func NewStructureObservationRepo(pool *pgxpool.Pool) *StructureObservationRepo {
	return &StructureObservationRepo{pool: pool, levels: NewOrchestrationRepo(pool)}
}

func (r *StructureObservationRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *StructureObservationRepo {
	r.crypto.configure(mode, ring)
	return r
}

func (r *StructureObservationRepo) ReadGestureSurroundings(ctx context.Context, asked domain.AskedGesture) (domain.GestureSurroundings, error) {
	var agents, sessions []int64
	for _, actor := range asked.Actors() {
		if actor != (domain.RecordedActor{}) {
			agents, sessions = append(agents, actor.Agent), append(sessions, actor.Session)
		}
	}
	var around domain.GestureSurroundings
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var actor domain.GestureActor
		var part, seat, countsFor, name, machine, code, login string
		var since *time.Time
		if err := rows.Scan(&part, &actor.Asked.Agent, &actor.Asked.Session, &actor.Session, &actor.Account, &actor.IsPerson, &actor.IsGuest,
			&actor.Lineage, &actor.Hold.CrewID, &seat, &countsFor, &name, &machine, &code, &login, &since); err != nil {
			return err
		}
		actor.Hold.Seat, actor.Hold.CountsFor = domain.SeatKey(seat), domain.SeatKey(countsFor)
		actor.Address = domain.GestureAddress(actor, name, machine, code, login)
		if since != nil {
			actor.Since = *since
		}
		switch part {
		case "asked":
			around.Asked = append(around.Asked, actor)
		case "present":
			around.Present = append(around.Present, actor)
		case "opener":
			around.Opener = actor
		}
		return nil
	}, `
		WITH actor AS (
			SELECT 'asked' AS part, named.agent_id, named.session_id, NULL::timestamptz AS moment, NULL::timestamptz AS since
			FROM unnest($1::bigint[], $2::bigint[]) AS named (agent_id, session_id)
			UNION ALL
			SELECT 'present', p.agent_id, COALESCE(p.session_id, 0), NULL::timestamptz, p.joined_at
			FROM thread_participants p
			WHERE p.thread_id = $3
			UNION ALL
			SELECT 'opener', COALESCE(t.created_by, 0), COALESCE(t.created_session, 0), t.created_at, t.created_at
			FROM threads t
			WHERE t.id = $3
		)
		SELECT actor.part, actor.agent_id, actor.session_id, COALESCE(s.id, 0), COALESCE(a.user_id, m.owner_user_id, 0),
		       COALESCE(a.agent_type = 'human', FALSE), COALESCE(a.agent_type = 'guest', FALSE),
		       COALESCE(s.lineage_id, -s.id, 0), COALESCE(held.crew_id, 0), COALESCE(held.seat_key, ''), COALESCE(held.counts_for_key, ''),
		       COALESCE(a.name, ''), COALESCE(m.name, ''), COALESCE(s.code, ''), COALESCE(person.login, ''), LEAST(actor.since, spoke.first_at)
		FROM actor
		LEFT JOIN sessions s ON s.id = CASE
			WHEN actor.session_id <> 0 THEN actor.session_id
			ELSE (SELECT min(live.id) FROM sessions live WHERE live.agent_id = actor.agent_id AND live.ended_at IS NULL HAVING count(*) = 1)
		END
		LEFT JOIN agents a ON a.id = COALESCE(s.agent_id, actor.agent_id)
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users person ON person.id = a.user_id
		LEFT JOIN LATERAL (
			SELECT h.crew_id, h.seat_key, h.counts_for_key
			FROM seat_holds h
			JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
			WHERE h.lineage_id = s.lineage_id
			  AND CASE WHEN actor.moment IS NULL THEN h.ended_at IS NULL
			           ELSE h.started_at <= actor.moment AND (h.ended_at IS NULL OR h.ended_at > actor.moment) END
			ORDER BY h.id DESC
			LIMIT 1
		) held ON TRUE
		LEFT JOIN LATERAL (
			SELECT min(said.created_at) AS first_at
			FROM sessions relay JOIN messages said ON said.author_session = relay.id AND said.thread_id = $3
			WHERE actor.part = 'present' AND relay.lineage_id = s.lineage_id AND relay.id <> s.id
			  AND EXISTS (SELECT 1 FROM crew_threads linked WHERE linked.thread_id = $3 AND linked.linked_at IS NOT NULL)
		) spoke ON TRUE
	`, agents, sessions, asked.Thread); err != nil {
		return domain.GestureSurroundings{}, fmt.Errorf("read who a gesture touches: %w", err)
	}
	if asked.Repeats != 0 {
		var err error
		if around.Reserved, err = readReservedCrew(ctx, QuerierFromContext(ctx, r.pool), asked.Repeats); err != nil {
			return domain.GestureSurroundings{}, err
		}
	}
	return around, nil
}

func (r *StructureObservationRepo) ReadCrewWork(ctx context.Context, crewID int64, asked domain.AskedGesture) (domain.CrewWork, bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	work := domain.CrewWork{CrewID: crewID}
	var stored, mode string
	var keyID *string
	lockSQL := ""
	if asked.LocksCrew() && canLockInTx(ctx) {
		lockSQL = "\n\t\tFOR NO KEY UPDATE OF c"
	}
	err := querier.QueryRow(ctx, `
		SELECT c.structure_id, c.version_number, c.mode, c.paused_at IS NOT NULL, st.owner_user_id, c.created_at, v.plan, v.content_key_id, v.validated_at IS NOT NULL,
		       EXISTS (
		           SELECT 1 FROM structure_change_crews touched
		           JOIN structure_changes ch ON ch.id = touched.change_id
		           WHERE touched.crew_id = c.id AND touched.state = 'waiting' AND ch.gesture = 'remove'
		       )
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE c.id = $1 AND c.removed_at IS NULL`+lockSQL+`
	`, crewID).Scan(&work.StructureID, &work.Version, &mode, &work.Situation.PausedManually, &work.Situation.Owner, &work.StartedAt, &stored, &keyID, &work.IsValidated, &work.WaitingRemoval)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CrewWork{}, false, nil
	}
	if err != nil {
		return domain.CrewWork{}, false, fmt.Errorf("read the plan of crew %d: %w", crewID, err)
	}
	work.Mode = domain.CrewMode(mode)
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", work.Situation.Owner), keyID, stored)
	if err != nil {
		return work, false, fmt.Errorf("open the plan of crew %d: %w", crewID, err)
	}
	if err := json.Unmarshal([]byte(opened), &work.Situation.Plan); err != nil {
		return work, false, fmt.Errorf("decode the plan of crew %d: %w", crewID, err)
	}
	if asked.NeedsLevels() {
		if work.Choices, err = r.levels.ListUserLevelModelChoices(ctx, work.Situation.Owner); err != nil {
			return work, false, err
		}
	}
	if asked.Repeats != 0 {
		if work.RepeatedSeat, err = readRepeatedSeat(ctx, querier, crewID, asked.Repeats); err != nil {
			return work, false, err
		}
	}
	if work.Situation.Sessions, err = readCrewSessions(ctx, querier, crewID, asked.Repeats, work.Choices); err != nil {
		return work, false, err
	}
	if work.Situation.IsShared, err = isSharedWithOwner(ctx, querier, asked.By.Session, work.Situation.Owner); err != nil {
		return work, false, err
	}
	if work.Situation.Absences, err = readCrewAbsences(ctx, querier, crewID); err != nil {
		return work, false, err
	}
	if asked.NeedsOpenThreads() {
		if work.Situation.Threads, err = readCrewOpenThreads(ctx, querier, crewID, asked.Thread); err != nil {
			return work, false, err
		}
	}
	return work, true, nil
}

func isSharedWithOwner(ctx context.Context, querier Querier, writerSessionID, ownerUserID int64) (bool, error) {
	if writerSessionID == 0 {
		return false, nil
	}
	var isShared bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			JOIN availabilities mine ON mine.agent_id = s.agent_id AND mine.liaison_session_id = s.id
			WHERE s.id = $1 AND m.owner_user_id <> $2
			  AND mine.revoked_at IS NULL AND (mine.expires_at IS NULL OR mine.expires_at > now())
			  AND mine.direction IN ('open', 'both')
			  AND mine.team_id IN (`+sharingTeamsSQL("m.owner_user_id", "$2")+`)
		)
	`, writerSessionID, ownerUserID).Scan(&isShared); err != nil {
		return false, fmt.Errorf("read whether session %d shares an agent with account %d: %w", writerSessionID, ownerUserID, err)
	}
	return isShared, nil
}

func readReservedCrew(ctx context.Context, querier Querier, actionID int64) (int64, error) {
	var crewID int64
	err := querier.QueryRow(ctx, `
		SELECT h.crew_id FROM seat_holds h
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		WHERE h.action_id = $1 ORDER BY h.id DESC LIMIT 1
	`, actionID).Scan(&crewID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("read the crew holding a place for launch %d: %w", actionID, err)
	}
	return crewID, nil
}

func readRepeatedSeat(ctx context.Context, querier Querier, crewID, actionID int64) (domain.SeatKey, error) {
	var seat string
	err := querier.QueryRow(ctx, `
		SELECT COALESCE(seat_key, '') FROM seat_holds WHERE crew_id = $1 AND action_id = $2 ORDER BY id DESC LIMIT 1
	`, crewID, actionID).Scan(&seat)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the seat of launch %d in crew %d: %w", actionID, crewID, err)
	}
	return domain.SeatKey(seat), nil
}

type crewSessionRun struct {
	tool, model, reasoning string
	parameters             []byte
}

func (run crewSessionRun) level(choices []domain.LevelModelChoice) (domain.CognitiveLevel, error) {
	launch, err := readReplayLaunch(run.parameters)
	if err != nil {
		return "", err
	}
	return domain.LevelRunBySession(run.tool, run.model, run.reasoning, launch.level, choices), nil
}

func readCrewSessions(ctx context.Context, querier Querier, crewID, repeatedActionID int64, choices []domain.LevelModelChoice) ([]domain.CrewSession, error) {
	var sessions []domain.CrewSession
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var session domain.CrewSession
		var seat, under string
		var run, launcher crewSessionRun
		var isAwake bool
		err := rows.Scan(&session.Lineage, &seat, &under, &run.tool, &run.model, &run.reasoning, &run.parameters,
			&session.LaunchedBy, &launcher.tool, &launcher.model, &launcher.reasoning, &launcher.parameters, &isAwake)
		if err != nil {
			return err
		}
		session.Seat, session.Under, session.CanAnswer = domain.SeatKey(seat), domain.SeatKey(under), session.Lineage != 0 && isAwake
		if session.Level, err = run.level(choices); err != nil {
			return err
		}
		if session.Seat == "" {
			if session.Ceiling, err = launcher.level(choices); err != nil {
				return err
			}
		}
		sessions = append(sessions, session)
		return nil
	}, `
		SELECT COALESCE(h.lineage_id, 0), COALESCE(h.seat_key, ''), COALESCE(h.counts_for_key, ''),
		       COALESCE(holder.agent_type, ''), COALESCE(relay.model, ''), COALESCE(relay.reasoning, ''), `+replayKeysSQL("spawn.parameters", replayLaunchKeys)+`,
		       COALESCE(launcher.lineage_id, -launcher.id, 0),
		       COALESCE(launching.agent_type, ''), COALESCE(launcher.model, ''), COALESCE(launcher.reasoning, ''), `+replayKeysSQL("launcher_spawn.parameters", replayLaunchKeys)+`,
		       relay.id IS NOT NULL AND relay.ended_at IS NULL
		FROM seat_holds h
		LEFT JOIN session_lineages l ON l.id = h.lineage_id
		LEFT JOIN sessions relay ON relay.id = l.current_session_id
		LEFT JOIN agents holder ON holder.id = relay.agent_id
		LEFT JOIN actions spawn ON spawn.id = COALESCE(relay.spawn_action_id, h.action_id)
		LEFT JOIN LATERAL (
			SELECT earliest.spawn_action_id
			FROM sessions earliest
			WHERE earliest.lineage_id = h.lineage_id
			ORDER BY earliest.started_at, earliest.id
			LIMIT 1
		) origin ON TRUE
		LEFT JOIN actions first_spawn ON first_spawn.id = COALESCE(origin.spawn_action_id, h.action_id)
		LEFT JOIN sessions launcher ON launcher.id = first_spawn.requester_session_id
		LEFT JOIN agents launching ON launching.id = launcher.agent_id
		LEFT JOIN actions launcher_spawn ON launcher_spawn.id = launcher.spawn_action_id
		WHERE h.crew_id = $1 AND h.ended_at IS NULL AND ($2::bigint IS NULL OR h.action_id IS DISTINCT FROM $2)
		ORDER BY h.id
	`, crewID, positiveInt64Ptr(&repeatedActionID)); err != nil {
		return nil, fmt.Errorf("read the sessions of crew %d: %w", crewID, err)
	}
	return sessions, nil
}

func readCrewOpenThreads(ctx context.Context, querier Querier, crewID, exceptThreadID int64) ([]domain.CrewThread, error) {
	var threads []domain.CrewThread
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		thread := domain.CrewThread{End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsFreely}}
		var seat string
		if err := rows.Scan(&thread.ID, &seat); err != nil {
			return err
		}
		thread.OpenedBy = domain.SeatKey(seat)
		threads = append(threads, thread)
		return nil
	}, `
		SELECT DISTINCT ON (t.id) t.id, COALESCE(h.seat_key, h.counts_for_key, '')
		FROM threads t
		JOIN sessions s ON s.id = t.created_session
		JOIN seat_holds h ON h.lineage_id = s.lineage_id AND h.crew_id = $1
		 AND h.started_at <= t.created_at AND (h.ended_at IS NULL OR h.ended_at > t.created_at)
		WHERE t.state = 'open' AND t.id <> $2
		  AND NOT EXISTS (SELECT 1 FROM announcement_takes taken WHERE taken.liaison_thread_id = t.id)
		ORDER BY t.id, h.id DESC
	`, crewID, exceptThreadID); err != nil {
		return nil, fmt.Errorf("read the open threads of crew %d: %w", crewID, err)
	}
	return threads, nil
}

func (r *StructureObservationRepo) RecordObservations(ctx context.Context, observations []domain.StructureObservation) error {
	querier := QuerierFromContext(ctx, r.pool)
	for _, observed := range observations {
		if _, err := querier.Exec(ctx, `
			INSERT INTO structure_observations
				(crew_id, structure_id, version_number, gesture, verdict, reason, seat_constraint, thread_constraint,
				 author_party, author_seat_key, author_lineage_id, thread_id, created_at, is_from_move)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, (SELECT id FROM threads WHERE id = $12), $13, $14)
		`, observed.CrewID, observed.StructureID, observed.Version, string(observed.Gesture), string(observed.Verdict), string(observed.Reason),
			nonEmptyStringPtr(string(observed.Ground.Seat)), nonEmptyStringPtr(string(observed.Ground.Thread)),
			string(observed.AuthorParty), nonEmptyStringPtr(string(observed.AuthorSeat)), positiveInt64Ptr(&observed.AuthorLineage),
			positiveInt64Ptr(&observed.ThreadID), observed.At, observed.IsFromMove); err != nil {
			return fmt.Errorf("record what the structure answers to a %s in crew %d: %w", observed.Gesture, observed.CrewID, err)
		}
	}
	return nil
}

func moveStructureObservations(ctx context.Context, querier Querier, from, into int64) error {
	if _, err := querier.Exec(ctx, `UPDATE structure_observations SET author_lineage_id = $2 WHERE author_lineage_id = $1`, from, into); err != nil {
		return fmt.Errorf("move the observations of lineage %d to lineage %d: %w", from, into, err)
	}
	return nil
}
