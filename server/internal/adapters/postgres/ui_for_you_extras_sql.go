package postgres

func forYouSectionsWaitCardSQL() string {
	return `
		SELECT 'wait_card'::text, row_number() OVER (ORDER BY w.since_key, w.action_id),
		       w.action_id, w.session_id, w.action_owner_user_id, 0::bigint, NULL::bigint, NULL::bigint, 0,
		       w.requested_at, NULL::timestamptz, NULL::timestamptz, FALSE, FALSE,
		       w.since_key, w.tool, w.handle, w.agent_type, w.repo, w.machine_name,
		       NULL::text, NULL::text, NULL::text, w.code, w.role,
		       w.parameters::jsonb, NULL::jsonb, NULL::text, w.content_key_id
		FROM (` + permissionWaitCardsSQL("$4", "$1") + `) AS w`
}

func forYouSectionsConsentSQL() string {
	installations := consentInstallationsSQL("$1", "$5")
	return `
		SELECT 'consent_installation'::text, row_number() OVER (ORDER BY ci.machine_name, ci.tool),
		       ci.installation_id, ci.machine_id, 0::bigint, 0::bigint, ci.account_id::bigint, NULL::bigint, 0,
		       ci.measured_at, ci.last_activity_at, NULL::timestamptz, FALSE, FALSE,
		       ci.machine_name, ci.tool, '', '', '', '',
		       ci.launch_consent_kind, ci.launch_consent_state, NULL::text, '', '',
		       ci.capabilities::jsonb, NULL::jsonb, NULL::text, NULL::text
		FROM (` + installations + `) AS ci
		UNION ALL
		SELECT 'consent_action'::text, row_number() OVER (ORDER BY ca.target_installation_id),
		       ca.id, ca.target_installation_id, ca.action_owner_user_id, 0::bigint, NULL::bigint, NULL::bigint, 0,
		       ca.finished_at, NULL::timestamptz, NULL::timestamptz, FALSE, FALSE,
		       ca.state, '', '', '', '', '',
		       NULL::text, NULL::text, NULL::text, '', '',
		       ca.result::jsonb, NULL::jsonb, NULL::text, ca.content_key_id
		FROM (` + lastConsentActionsSQL("ANY(SELECT waiting.installation_id FROM ("+installations+") AS waiting)", "$6") + `) AS ca
		UNION ALL
		SELECT 'consent_choice'::text, row_number() OVER (),
		       0::bigint, ch.machine_id, 0::bigint, 0::bigint, NULL::bigint, NULL::bigint, 0,
		       NULL::timestamptz, NULL::timestamptz, NULL::timestamptz, FALSE, FALSE,
		       ch.kind, ch.key, ch.state, '', '', '',
		       NULL::text, NULL::text, NULL::text, '', '',
		       NULL::jsonb, NULL::jsonb, NULL::text, NULL::text
		FROM (` + launchInventoryChoicesSQL("$1") + `) AS ch
		WHERE EXISTS (SELECT 1 FROM (` + installations + `) AS waiting)`
}

const forYouSectionsRepoColorSQL = `
		SELECT 'repo_color'::text, row_number() OVER (),
		       0::bigint, 0::bigint, 0::bigint, 0::bigint, NULL::bigint, NULL::bigint, rc.slot::integer,
		       NULL::timestamptz, NULL::timestamptz, NULL::timestamptz, FALSE, FALSE,
		       rc.repo, '', '', '', '', '',
		       rc.color, NULL::text, NULL::text, '', '',
		       NULL::jsonb, NULL::jsonb, NULL::text, NULL::text
		FROM repo_colors rc
		WHERE rc.owner_user_id = $1`
