package postgres

func threadReservedToSQL(threadIDColumn string) string {
	return `COALESCE((
		SELECT reserving.owner_user_id FROM crew_threads reserved JOIN structures reserving ON reserving.id = reserved.structure_id
		WHERE reserved.thread_id = ` + threadIDColumn + ` AND reserved.reserved_to_owner AND reserved.left_plan_at IS NULL
	), 0)`
}

func keptThreadSQL(threadIDColumn string) string {
	return `EXISTS (
		SELECT 1 FROM crew_threads standing
		WHERE standing.thread_id = ` + threadIDColumn + ` AND standing.plan_object = 'thread' AND standing.left_plan_at IS NULL
	)`
}
