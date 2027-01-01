package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type StructureReplayRepo struct {
	pool *pgxpool.Pool
}

func NewStructureReplayRepo(pool *pgxpool.Pool) *StructureReplayRepo {
	return &StructureReplayRepo{pool: pool}
}

func (r *StructureReplayRepo) RecordedActivity(ctx context.Context, codes []string, since, until time.Time) (domain.RecordedActivity, error) {
	reading := structureReplayReading{levels: NewOrchestrationRepo(r.pool), activity: domain.RecordedActivity{Since: since, Until: until}}
	err := NewTxManager(r.pool).WithinTxOptions(ctx, ports.TxOptions{ReadOnly: true}, func(txCtx context.Context) error {
		reading.db = QuerierFromContext(txCtx, r.pool)
		for _, read := range []func(context.Context) error{
			reading.readAgents, reading.readSessions,
			func(ctx context.Context) error { return reading.readThreads(ctx, codes) },
			reading.readOpenings, reading.readThreadEvents, reading.readPresent, reading.readLaunches,
			reading.readWakeups, reading.readRequests, reading.readDocuments, reading.readHandoffs, reading.readEfforts,
		} {
			if err := read(txCtx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.RecordedActivity{}, err
	}
	return reading.activity, nil
}

type structureReplayReading struct {
	db       Querier
	levels   *OrchestrationRepo
	activity domain.RecordedActivity
	sessions map[int64]replaySessionRow
	threads  []int64
}

type replaySessionRow struct {
	session                domain.RecordedSession
	tool, model, reasoning string
	choices                []domain.LevelModelChoice
}

func (row replaySessionRow) levelAt(reasoning string, asked domain.CognitiveLevel) domain.CognitiveLevel {
	return domain.LevelRunBySession(row.tool, row.model, reasoning, asked, row.choices)
}

func (reading *structureReplayReading) addGesture(gesture domain.RecordedGesture) {
	reading.activity.Gestures = append(reading.activity.Gestures, gesture)
}

func collectReplay[T any](ctx context.Context, db Querier, what, query string, scan pgx.RowToFunc[T], args ...any) ([]T, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read the %s to replay: %w", what, err)
	}
	collected, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("scan the %s to replay: %w", what, err)
	}
	return collected, nil
}

func (reading *structureReplayReading) readAgents(ctx context.Context) (err error) {
	reading.activity.Agents, err = collectReplay(ctx, reading.db, "agents", `
		SELECT a.id, COALESCE(a.user_id, m.owner_user_id, 0), a.agent_type = 'human',
		       a.agent_type = 'guest' OR EXISTS (SELECT 1 FROM gateways g WHERE g.agent_id = a.id)
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		ORDER BY a.id
	`, func(row pgx.CollectableRow) (agent domain.RecordedAgent, err error) {
		err = row.Scan(&agent.ID, &agent.Account, &agent.IsPerson, &agent.IsGuest)
		return agent, err
	})
	return err
}

func (reading *structureReplayReading) readSessions(ctx context.Context) error {
	accounts := map[int64]int64{}
	for _, agent := range reading.activity.Agents {
		accounts[agent.ID] = agent.Account
	}
	owners := make([]int64, 0, len(accounts))
	for _, account := range accounts {
		owners = append(owners, account)
	}
	choices, err := reading.levels.ListUserLevelModelChoicesByOwners(ctx, owners)
	if err != nil {
		return fmt.Errorf("read the level choices to replay: %w", err)
	}
	rows, err := collectReplay(ctx, reading.db, "sessions", `
		SELECT s.id, COALESCE(s.lineage_id, -s.id), s.agent_id, COALESCE(sa.requester_session_id, 0),
		       s.code, s.started_at, s.ended_at,
		       EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated'),
		       a.agent_type, COALESCE(s.model, ''),
		       COALESCE(CASE
		           WHEN EXISTS (SELECT 1 FROM actions e WHERE e.target_session_id = s.id AND e.type = $2 AND e.state = 'done')
		           THEN sa.parameters->>'reasoning'
		           ELSE s.reasoning
		       END, ''),
		       jsonb_build_object('level', sa.parameters->'level', 'rank', sa.parameters->'rank')
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		WHERE s.started_at < $1
		ORDER BY s.id
	`, func(row pgx.CollectableRow) (replaySessionRow, error) {
		var (
			read  replaySessionRow
			asked []byte
		)
		session := &read.session
		if err := row.Scan(&session.ID, &session.Lineage, &session.Agent, &session.LaunchedBy,
			&session.Code, &session.StartedAt, &session.EndedAt, &session.IsAsleep,
			&read.tool, &read.model, &read.reasoning, &asked); err != nil {
			return replaySessionRow{}, fmt.Errorf("scan a session: %w", err)
		}
		read.choices = choices[accounts[session.Agent]]
		session.Level = read.levelAt(read.reasoning, domain.CognitiveLevel(domain.ParseActionLaunchLevel(asked)))
		return read, nil
	}, reading.activity.Until, domain.ActionTypeSessionEffortSet)
	if err != nil {
		return err
	}
	reading.sessions = make(map[int64]replaySessionRow, len(rows))
	for _, row := range rows {
		reading.sessions[row.session.ID] = row
		reading.activity.Sessions = append(reading.activity.Sessions, row.session)
	}
	return nil
}

func (reading *structureReplayReading) readThreads(ctx context.Context, codes []string) (err error) {
	reading.activity.Threads, err = collectReplay(ctx, reading.db, "threads", `
		WITH owned AS (
			SELECT a.id AS agent_id, COALESCE(a.user_id, m.owner_user_id) AS account
			FROM agents a
			JOIN machines m ON m.id = a.machine_id
			WHERE COALESCE(a.user_id, m.owner_user_id) IN (
				SELECT COALESCE(ca.user_id, cm.owner_user_id)
				FROM sessions cs
				JOIN agents ca ON ca.id = cs.agent_id
				JOIN machines cm ON cm.id = ca.machine_id
				WHERE cs.code = ANY($3::text[])
			)
		)
		SELECT t.id, EXISTS (SELECT 1 FROM announcement_takes k WHERE k.liaison_thread_id = t.id)
		FROM threads t
		WHERE t.created_at < $2
		  AND (t.state = 'open' OR t.last_activity_at >= $1)
		  AND (
		      t.owner_user_id IN (SELECT account FROM owned)
		      OR EXISTS (SELECT 1 FROM thread_participants p WHERE p.thread_id = t.id AND p.agent_id IN (SELECT agent_id FROM owned))
		      OR EXISTS (
		          SELECT 1 FROM messages m
		          WHERE m.thread_id = t.id
		            AND (m.author_agent IN (SELECT agent_id FROM owned) OR m.caused_by_agent IN (SELECT agent_id FROM owned))
		      )
		  )
		ORDER BY t.id
	`, func(row pgx.CollectableRow) (thread domain.RecordedThread, err error) {
		err = row.Scan(&thread.ID, &thread.IsLiaison)
		return thread, err
	}, reading.activity.Since, reading.activity.Until, slices.Compact(slices.Sorted(slices.Values(codes))))
	for _, thread := range reading.activity.Threads {
		reading.threads = append(reading.threads, thread.ID)
	}
	return err
}
