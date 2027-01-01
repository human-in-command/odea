package postgres

import (
	"encoding/json"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var forYouHistoryStructureRequestsBranchSQL = `
	SELECT 'structure_request'::text AS kind,
	       ch.id AS id,
	       ch.state AS sub_state,
	       ch.state AS raw_outcome,
	       named.name AS title,
	       COALESCE(ch.reason, '') AS summary,
	       COALESCE(answer.reason, '') AS detail,
	       COALESCE(ra.name, '') AS actor_handle,
	       rm.name AS actor_machine,
	       COALESCE(rm.owner_user_id <> $1, FALSE) AS actor_hidden,
	       COALESCE(ra.id, 0)::bigint AS actor_id,
	       COALESCE(ra.agent_type, '') AS actor_type,
	       st.owner_user_id::bigint AS actor_owner_id,
	       ''::text AS actor_owner_name,
	       FALSE AS actor_is_guest,
	       rs.code AS actor_session_code,
	       rs.role AS actor_session_role,
	       NULLIF(ra.repo, '') AS actor_repo,
	       COALESCE(NULLIF(u.display_name, ''), u.login, '') AS decided_by,
	       COALESCE(answer.answered_by = $1, FALSE) AS decided_by_me,
	       NULL::bigint AS machine_id,
	       ''::text AS machine_name,
	       ''::text AS tool,
	       NULL::bigint AS thread_id,
	       ''::text AS thread_subject,
	       NULL::text AS thread_content_key_id,
	       NULL::bigint AS thread_team_id,
	       NULL::bigint AS session_id,
	       NULL::bigint AS repository_id,
	       ''::text AS repository_key,
	       '{}'::text[] AS spaces,
	       FALSE AS all_spaces,
	       NULL::int AS int1,
	       NULL::int AS int2,
	       0::int AS int3,
	       0::int AS int4,
	       ''::text AS user_code,
	       ''::text AS requested_ip,
	       NULL::int AS color_slot,
	       NULL::text AS color_hex,
	       ch.created_at AS created_at,
	       ch.closed_at AS decided_at,
	       jsonb_build_object('structure_id', ch.structure_id, 'gesture', ch.gesture, 'name_key_id', named.content_key_id,
	                          'reason_key_id', ch.content_key_id, 'answer_key_id', answer.content_key_id) AS result_json,
	       NULL::text AS result_key_id
	FROM structure_changes ch
	JOIN structures st ON st.id = ch.structure_id
	JOIN structure_versions named ON named.structure_id = ch.structure_id AND named.number = ch.version_number
	LEFT JOIN structure_change_answers answer ON answer.change_id = ch.id
	LEFT JOIN sessions rs ON rs.id = ch.author_session_id
	LEFT JOIN agents ra ON ra.id = rs.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN users u ON u.id = answer.answered_by
	WHERE st.owner_user_id = $1
	  AND ch.closed_at IS NOT NULL
	ORDER BY decided_at DESC, ch.id DESC
	LIMIT $2
`

func (r *UIRepo) applyStructureRequestFacts(row *uiports.UIForYouHistoryEntryRow, ownerUserID int64, resultJSON []byte) error {
	var facts struct {
		StructureID int64                    `json:"structure_id"`
		Gesture     domain.CrewChangeGesture `json:"gesture"`
		NameKeyID   *string                  `json:"name_key_id"`
		ReasonKeyID *string                  `json:"reason_key_id"`
		AnswerKeyID *string                  `json:"answer_key_id"`
	}
	if err := json.Unmarshal(resultJSON, &facts); err != nil {
		return fmt.Errorf("decode structure request %d facts: %w", row.ID, err)
	}
	row.StructureID, row.Gesture = &facts.StructureID, facts.Gesture
	for _, text := range []struct {
		table, column string
		keyID         *string
		value         *string
	}{
		{"structure_versions", "name", facts.NameKeyID, &row.Title},
		{"structure_changes", "reason", facts.ReasonKeyID, &row.Summary},
		{"structure_change_answers", "reason", facts.AnswerKeyID, &row.Detail},
	} {
		if *text.value == "" {
			continue
		}
		opened, err := r.crypto.readOptionalContentText(domain.OwnerContentScope(text.table, text.column, ownerUserID), text.keyID, text.value)
		if err != nil {
			return fmt.Errorf("open %s.%s of structure request %d: %w", text.table, text.column, row.ID, err)
		}
		*text.value = opened
	}
	return nil
}
