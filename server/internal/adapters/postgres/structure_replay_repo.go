package postgres

import (
	"context"
	"fmt"
	"maps"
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
	accounts map[int64]int64
	sessions map[int64]replaySessionRow
	threads  []int64
}

type replaySessionRow struct {
	session     domain.RecordedSession
	tool, model string
	choices     []domain.LevelModelChoice
}

func (row replaySessionRow) levelAt(reasoning string, asked domain.CognitiveLevel) domain.CognitiveLevel {
	return domain.LevelRunBySession(row.tool, row.model, reasoning, asked, row.choices)
}

type replayLaunch struct {
	Level     any    `json:"level"`
	Rank      any    `json:"rank"`
	HandoffID int64  `json:"handoff_id"`
	Reasoning string `json:"reasoning"`
	level     domain.CognitiveLevel
}

func readReplayLaunch(parameters []byte) (replayLaunch, error) {
	launch, err := readReplayKeys[replayLaunch](parameters)
	launch.level = domain.CognitiveLevel(domain.ParseActionLaunchLevel(parameters))
	return launch, err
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
	reading.accounts = map[int64]int64{}
	for _, agent := range reading.activity.Agents {
		reading.accounts[agent.ID] = agent.Account
	}
	choices, err := reading.levels.ListUserLevelModelChoicesByOwners(ctx, slices.Collect(maps.Values(reading.accounts)))
	if err != nil {
		return fmt.Errorf("read the level choices to replay: %w", err)
	}
	rows, err := collectReplay(ctx, reading.db, "sessions", `
		SELECT s.id, COALESCE(s.lineage_id, -s.id), s.agent_id, COALESCE(sa.requester_session_id, 0),
		       s.code, COALESCE(sa.requested_at, s.started_at), s.started_at, s.ended_at, COALESCE(s.end_reason, ''),
		       EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated'),
		       EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'done' AND h.successor_session_id IS NOT NULL),
		       a.agent_type, COALESCE(s.model, ''), COALESCE(s.reasoning, ''),
		       EXISTS (SELECT 1 FROM actions e WHERE e.target_session_id = s.id AND e.type = $2 AND e.state = 'done'),
		       `+replayKeysSQL("sa.parameters", replayLaunchKeys)+`
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		WHERE s.started_at < $1
		ORDER BY s.id
	`, func(row pgx.CollectableRow) (replaySessionRow, error) {
		var (
			read       replaySessionRow
			reasoning  string
			isChanged  bool
			parameters []byte
		)
		session := &read.session
		if err := row.Scan(&session.ID, &session.Lineage, &session.Agent, &session.LaunchedBy,
			&session.Code, &session.AskedAt, &session.StartedAt, &session.EndedAt, &session.EndReason, &session.IsAsleep, &session.HasRelay,
			&read.tool, &read.model, &reasoning, &isChanged, &parameters); err != nil {
			return replaySessionRow{}, fmt.Errorf("scan a session: %w", err)
		}
		launch, err := readReplayLaunch(parameters)
		if err != nil {
			return replaySessionRow{}, err
		}
		if isChanged {
			reasoning = launch.Reasoning
		}
		read.choices = choices[reading.accounts[session.Agent]]
		session.Level = read.levelAt(reasoning, launch.level)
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

func (reading *structureReplayReading) ownersOf(codes []string) []int64 {
	owners := map[int64]bool{}
	for _, row := range reading.sessions {
		if account := reading.accounts[row.session.Agent]; account != 0 && slices.Contains(codes, row.session.Code) {
			owners[account] = true
		}
	}
	return slices.Sorted(maps.Keys(owners))
}

func (reading *structureReplayReading) readThreads(ctx context.Context, codes []string) (err error) {
	reading.activity.Threads, err = collectReplay(ctx, reading.db, "threads", `
		WITH owned AS (
			SELECT a.id AS agent_id
			FROM agents a
			JOIN machines m ON m.id = a.machine_id
			WHERE COALESCE(a.user_id, m.owner_user_id) = ANY($3::bigint[])
		)
		SELECT t.id, EXISTS (SELECT 1 FROM announcement_takes k WHERE k.liaison_thread_id = t.id)
		FROM threads t
		WHERE t.created_at < $2
		  AND (t.state = 'open' OR t.last_activity_at >= $1)
		  AND (
		      t.owner_user_id = ANY($3::bigint[])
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
	}, reading.activity.Since, reading.activity.Until, reading.ownersOf(codes))
	for _, thread := range reading.activity.Threads {
		reading.threads = append(reading.threads, thread.ID)
	}
	return err
}
