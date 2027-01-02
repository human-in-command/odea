package postgres

func sessionIsStoppingSQL(lineAlias, actionTypeParam string) string {
	return `EXISTS (
	SELECT 1 FROM actions act
	WHERE act.target_session_id = ` + lineAlias + `.current_session_id AND act.type = ` + actionTypeParam + ` AND act.state IN ('requested', 'in_progress')
)`
}

func sessionIsAwaySQL(lineAlias string) string {
	return `(EXISTS (
	SELECT 1 FROM sessions cur WHERE cur.id = ` + lineAlias + `.current_session_id AND cur.ended_at IS NOT NULL
) OR EXISTS (
	SELECT 1 FROM handoffs away
	WHERE away.session_id = ` + lineAlias + `.current_session_id AND away.state IN ('hibernated', 'launch')
))`
}

const lineageWasAwayAtMessageSQL = `NOT EXISTS (
	SELECT 1 FROM sessions relay
	WHERE relay.lineage_id = line.id
	  AND relay.started_at <= m.created_at
	  AND (relay.ended_at IS NULL OR relay.ended_at > m.created_at)
	  AND NOT EXISTS (
	      SELECT 1 FROM handoffs away
	      WHERE away.session_id = relay.id
	        AND away.state <> 'handoff_note'
	        AND away.deposited_at IS NOT NULL
	        AND away.deposited_at <= m.created_at
	        AND (away.done_at IS NULL OR away.done_at > m.created_at)
	        AND (away.abandoned_at IS NULL OR away.abandoned_at > m.created_at)
	  )
)`

const lineageWasStoppingActionAtMessageSQL = `EXISTS (
	SELECT 1 FROM sessions relay
	JOIN actions act ON act.target_session_id = relay.id
	WHERE relay.lineage_id = line.id
	  AND act.type = $2
	  AND act.state <> 'rejected'
	  AND act.requested_at <= m.created_at
	  AND (act.finished_at IS NULL OR act.finished_at > m.created_at)
)`

var seatColleagueTakesSQL = `EXISTS (
	SELECT 1
	FROM crew_threads ct
	JOIN seat_holds mine ON mine.crew_id = ct.crew_id AND mine.lineage_id = s.lineage_id
	     AND mine.seat_key IS NOT NULL AND mine.ended_at IS NULL
	JOIN seat_holds held ON held.crew_id = mine.crew_id AND held.seat_key = mine.seat_key AND held.lineage_id <> mine.lineage_id
	     AND (held.ended_at IS NULL OR m.created_at <= held.ended_at)
	CROSS JOIN LATERAL (
	    SELECT (SELECT min(relay.started_at) FROM sessions relay WHERE relay.lineage_id = line.id) AS since,
	           (mine.stops_since IS NOT NULL OR ` + sessionIsStoppingSQL("line", "$2") + `) AS is_stopping,
	           ` + sessionIsAwaySQL("line") + ` AS is_away,
	           ((mine.stops_since IS NOT NULL AND mine.stops_since <= m.created_at) OR ` + lineageWasStoppingActionAtMessageSQL + `) AS was_stopping_at,
	           ` + lineageWasAwayAtMessageSQL + ` AS was_away_at
	    FROM session_lineages line
	    WHERE line.id = mine.lineage_id
	) me
	CROSS JOIN LATERAL (
	    SELECT (SELECT min(relay.started_at) FROM sessions relay WHERE relay.lineage_id = line.id) AS since,
	           (held.stops_since IS NOT NULL OR ` + sessionIsStoppingSQL("line", "$2") + `) AS is_stopping,
	           ` + sessionIsAwaySQL("line") + ` AS is_away,
	           ((held.stops_since IS NOT NULL AND held.stops_since <= m.created_at) OR ` + lineageWasStoppingActionAtMessageSQL + `) AS was_stopping_at,
	           ` + lineageWasAwayAtMessageSQL + ` AS was_away_at,
	           held.ended_at IS NULL AND EXISTS (
	               SELECT 1 FROM thread_participants there
	               WHERE there.thread_id = m.thread_id AND there.session_id = line.current_session_id AND there.reads_from <= m.id
	           ) AS is_there,
	           EXISTS (
	               SELECT 1 FROM sessions relay
	               LEFT JOIN thread_receipts seen ON seen.session_id = relay.id AND seen.thread_id = m.thread_id
	               WHERE relay.lineage_id = line.id AND (relay.id = m.author_session OR seen.received_upto >= m.id)
	           ) AS has_it,
	           EXISTS (
	               SELECT 1 FROM request_statuses rs
	               JOIN sessions asked ON asked.id = rs.session_id
	               WHERE rs.message_id = m.id AND asked.lineage_id = line.id
	           ) OR (NOT m.reply_to_defaulted AND EXISTS (
	               SELECT 1 FROM messages parent
	               JOIN sessions asking ON asking.id = parent.author_session
	               WHERE parent.id = m.reply_to AND asking.lineage_id = line.id
	           )) AS is_aimed_at
	    FROM session_lineages line
	    WHERE line.id = held.lineage_id
	) colleague
	WHERE ct.thread_id = m.thread_id AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
	  AND (
	      (colleague.is_aimed_at AND (colleague.is_there OR colleague.has_it))
	      OR (held.started_at <= m.created_at AND (
	          (colleague.is_there AND (colleague.is_stopping, colleague.is_away, colleague.since, held.started_at, held.id) < (me.is_stopping, me.is_away, me.since, mine.started_at, mine.id))
	          OR (colleague.has_it AND (colleague.was_stopping_at, colleague.was_away_at, colleague.since, held.started_at, held.id) < (me.was_stopping_at, me.was_away_at, me.since, mine.started_at, mine.id))
	      ))
	  )
)`
