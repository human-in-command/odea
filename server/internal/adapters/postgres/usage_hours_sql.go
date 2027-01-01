package postgres

const usageRowsSQL = `(
	SELECT session_id, minute, TRUE AS detailed, reasoning, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
	       cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens, prompt_tokens_per_call, requests::bigint AS requests
	FROM activity_minutes
	UNION ALL
	SELECT session_id, hour, FALSE, NULLIF(reasoning, ''), input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
	       cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens, prompt_tokens_per_call, requests
	FROM usage_hours
)`

const purgeActivityMinutesSQL = `
WITH gone AS (
	DELETE FROM activity_minutes WHERE minute < $1 RETURNING *
), kept AS (
	INSERT INTO usage_hours AS k (
		session_id, hour, price_band, counted_prompts, reasoning, working_seconds, input_tokens, output_tokens, cache_read_tokens,
		cache_write_tokens, cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens, prompt_tokens_per_call, requests
	)
	SELECT g.session_id, date_trunc('hour', g.minute, 'UTC'), band.price_band, prompts.counted, COALESCE(g.reasoning, ''),
	       SUM(g.working_seconds),
	       SUM(g.input_tokens), SUM(g.output_tokens), SUM(g.cache_read_tokens),
	       SUM(g.cache_write_tokens), SUM(g.cache_write_5m_tokens), SUM(g.cache_write_1h_tokens),
	       CASE WHEN prompts.counted THEN SUM(g.prompt_tokens) END,
	       COALESCE(
	           SUM(g.prompt_tokens_per_call * g.requests) FILTER (WHERE g.prompt_tokens_per_call IS NOT NULL)
	               / NULLIF(SUM(g.requests) FILTER (WHERE g.prompt_tokens_per_call IS NOT NULL), 0),
	           MAX(g.prompt_tokens_per_call)),
	       SUM(g.requests)
	FROM gone g
	CROSS JOIN LATERAL (SELECT COALESCE(g.requests, 0) > 0 AND g.prompt_tokens IS NOT NULL AS counted) prompts
	CROSS JOIN LATERAL (
		SELECT COUNT(*)::smallint AS price_band
		FROM unnest($2::bigint[]) AS threshold(above)
		WHERE CASE WHEN prompts.counted THEN g.prompt_tokens::numeric / g.requests ELSE g.prompt_tokens_per_call END > threshold.above
	) band
	WHERE g.working_seconds + g.input_tokens + g.output_tokens + g.cache_read_tokens + COALESCE(g.cache_write_tokens, 0) > 0
	   OR COALESCE(g.requests, 0) > 0
	GROUP BY g.session_id, date_trunc('hour', g.minute, 'UTC'), band.price_band, prompts.counted, COALESCE(g.reasoning, '')
	ON CONFLICT (session_id, hour, price_band, counted_prompts, reasoning) DO UPDATE
	SET working_seconds = k.working_seconds + EXCLUDED.working_seconds,
	    input_tokens = k.input_tokens + EXCLUDED.input_tokens,
	    output_tokens = k.output_tokens + EXCLUDED.output_tokens,
	    cache_read_tokens = k.cache_read_tokens + EXCLUDED.cache_read_tokens,
	    cache_write_tokens = COALESCE(k.cache_write_tokens + EXCLUDED.cache_write_tokens, k.cache_write_tokens, EXCLUDED.cache_write_tokens),
	    cache_write_5m_tokens = COALESCE(k.cache_write_5m_tokens + EXCLUDED.cache_write_5m_tokens, k.cache_write_5m_tokens, EXCLUDED.cache_write_5m_tokens),
	    cache_write_1h_tokens = COALESCE(k.cache_write_1h_tokens + EXCLUDED.cache_write_1h_tokens, k.cache_write_1h_tokens, EXCLUDED.cache_write_1h_tokens),
	    prompt_tokens = COALESCE(k.prompt_tokens + EXCLUDED.prompt_tokens, k.prompt_tokens, EXCLUDED.prompt_tokens),
	    prompt_tokens_per_call = COALESCE(
	        (k.prompt_tokens_per_call * k.requests + EXCLUDED.prompt_tokens_per_call * EXCLUDED.requests)
	            / NULLIF(k.requests + EXCLUDED.requests, 0),
	        GREATEST(k.prompt_tokens_per_call, EXCLUDED.prompt_tokens_per_call)),
	    requests = COALESCE(k.requests + EXCLUDED.requests, k.requests, EXCLUDED.requests)
)
SELECT COUNT(*) FROM gone`
