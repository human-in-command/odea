package postgres

const forYouMainLaunchRefusalSQL = `
		SELECT 'launch_refusal'::text AS section,
		       row_number() OVER (ORDER BY lr_src.occurred_at DESC, lr_src.id DESC) AS ord,
		       lr_src.id AS id1, lr_src.machine_id AS id2, lr_src.session_id AS id3, lr_src.action_id AS id4,
		       lr_src.handoff_id AS opt1,
		       NULL::integer AS i1, NULL::integer AS i2, NULL::integer AS i3,
		       FALSE AS b1, FALSE AS b2, FALSE AS b3, FALSE AS b4,
		       lr_src.occurred_at AS ts1, NULL::timestamptz AS ts2, NULL::timestamptz AS ts3,
		       NULL::timestamptz AS ts4, NULL::timestamptz AS ts5, NULL::timestamptz AS ts6,
		       lr_src.kind AS s1, lr_src.machine_name AS s2, lr_src.session_code AS s3, lr_src.session_name AS s4,
		       lr_src.repo AS s5, lr_src.reason_code AS s6, lr_src.reason AS s7,
		       lr_src.thread_id_text AS s8, lr_src.thread_subject AS s9, lr_src.thread_key_id AS s10,
		       NULL::text AS s11, NULL::text AS s12, NULL::text AS s13, NULL::text AS s14, NULL::text AS s15,
		       NULL::jsonb AS j1, NULL::jsonb AS j2, lr_src.tried_tools AS arr1, lr_src.content_key_id AS tk1
		FROM (
			SELECT lr.id, lr.machine_id, COALESCE(lr.session_id, 0) AS session_id,
			       COALESCE(lr.action_id, 0) AS action_id, lr.handoff_id,
			       lr.occurred_at, lr.kind, COALESCE(m.name, '') AS machine_name,
			       COALESCE(s.code, '') AS session_code,
			       COALESCE(NULLIF(s.role, ''), s.code, '') AS session_name,
			       lr.repo, lr.reason_code, lr.reason,
			       COALESCE(t.id::text, '') AS thread_id_text,
			       COALESCE(t.subject, '') AS thread_subject,
			       t.content_key_id AS thread_key_id,
			       lr.tried_tools, lr.content_key_id
			FROM launch_refusals lr
			JOIN machines m ON m.id = lr.machine_id
			LEFT JOIN sessions s ON s.id = lr.session_id
			LEFT JOIN threads t ON t.id = lr.thread_id AND ` + uiUserSeesThreadSQL + `
			WHERE lr.owner_user_id = $1
			  AND lr.seen_at IS NULL
			ORDER BY lr.occurred_at DESC, lr.id DESC
			LIMIT 50
		) AS lr_src`
