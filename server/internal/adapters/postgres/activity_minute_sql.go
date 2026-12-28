package postgres

const activityMinuteColumnsSQL = `session_id, minute, working_seconds, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens, prompt_tokens_per_call, requests, reasoning`

const activityMinuteUpsertSQL = `
ON CONFLICT (session_id, minute) DO UPDATE
		SET working_seconds = activity_minutes.working_seconds + EXCLUDED.working_seconds,
		    input_tokens = activity_minutes.input_tokens + EXCLUDED.input_tokens,
		    output_tokens = activity_minutes.output_tokens + EXCLUDED.output_tokens,
		    cache_read_tokens = activity_minutes.cache_read_tokens + EXCLUDED.cache_read_tokens,
		    cache_write_tokens = CASE
		        WHEN activity_minutes.cache_write_tokens IS NULL AND EXCLUDED.cache_write_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_tokens, 0) + COALESCE(EXCLUDED.cache_write_tokens, 0)
		    END,
		    cache_write_5m_tokens = CASE
		        WHEN activity_minutes.cache_write_5m_tokens IS NULL AND EXCLUDED.cache_write_5m_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_5m_tokens, 0) + COALESCE(EXCLUDED.cache_write_5m_tokens, 0)
		    END,
		    cache_write_1h_tokens = CASE
		        WHEN activity_minutes.cache_write_1h_tokens IS NULL AND EXCLUDED.cache_write_1h_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_1h_tokens, 0) + COALESCE(EXCLUDED.cache_write_1h_tokens, 0)
		    END,
		    prompt_tokens = CASE
		        WHEN activity_minutes.prompt_tokens IS NULL AND EXCLUDED.prompt_tokens IS NULL THEN NULL
		        WHEN activity_minutes.prompt_tokens IS NOT NULL AND EXCLUDED.prompt_tokens IS NOT NULL
		            THEN activity_minutes.prompt_tokens + EXCLUDED.prompt_tokens
		        WHEN activity_minutes.prompt_tokens IS NULL AND COALESCE(activity_minutes.requests, 0) = 0
		            THEN EXCLUDED.prompt_tokens
		        WHEN EXCLUDED.prompt_tokens IS NULL AND COALESCE(EXCLUDED.requests, 0) = 0
		            THEN activity_minutes.prompt_tokens
		        ELSE NULL
		    END,
		    prompt_tokens_per_call = CASE
		        WHEN activity_minutes.prompt_tokens_per_call IS NULL AND EXCLUDED.prompt_tokens_per_call IS NULL THEN NULL
		        WHEN activity_minutes.prompt_tokens_per_call IS NULL THEN EXCLUDED.prompt_tokens_per_call
		        WHEN EXCLUDED.prompt_tokens_per_call IS NULL THEN activity_minutes.prompt_tokens_per_call
		        WHEN COALESCE(activity_minutes.requests, 0)::bigint + COALESCE(EXCLUDED.requests, 0)::bigint > 0 THEN
		            (
		                COALESCE(activity_minutes.prompt_tokens_per_call, 0) * COALESCE(activity_minutes.requests, 0)::bigint +
		                COALESCE(EXCLUDED.prompt_tokens_per_call, 0) * COALESCE(EXCLUDED.requests, 0)::bigint
		            ) / (COALESCE(activity_minutes.requests, 0)::bigint + COALESCE(EXCLUDED.requests, 0)::bigint)
		        ELSE EXCLUDED.prompt_tokens_per_call
		    END,
		    requests = CASE
		        WHEN activity_minutes.requests IS NULL AND EXCLUDED.requests IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.requests, 0) + COALESCE(EXCLUDED.requests, 0)
		    END,
		    reasoning = COALESCE(activity_minutes.reasoning, EXCLUDED.reasoning)`
