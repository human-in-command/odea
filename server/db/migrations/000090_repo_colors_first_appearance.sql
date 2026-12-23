-- One-time catch-up for the Network repository colors: register a repo_colors
-- row for every project that never got one, so a project's color is written at
-- its first appearance and never moves again. Additive, idempotent,
-- single-transaction migration:
--   - for each owner, walks the island keys of their active projects,
--   - skips keys that already have a row (an operator choice never moves),
--   - assigns the least-used slot of the 14-tint palette among the colors of
--     the owner's active projects only, counting the rows assigned along the
--     way.

DO $$
DECLARE
    palette CONSTANT INT := 14;
    v_owner_id BIGINT;
    v_keys TEXT[];
    v_key TEXT;
    v_usage INT[];
    v_slot INT;
    v_min_count INT;
    v_i INT;
BEGIN
    FOR v_owner_id IN
        SELECT DISTINCT owner_user_id FROM repositories WHERE merged_into_id IS NULL
    LOOP
        -- The island key mirrors domain.ProjectIslandKey: the last "/" segment
        -- of the display name (else of the canonical key), lowercased with
        -- underscores as dashes.
        v_keys := ARRAY(
            SELECT DISTINCT k.island_key
            FROM repositories r
            CROSS JOIN LATERAL (
                SELECT trim(both ' ' from r.display_name) AS display,
                       trim(both ' ' from r.canonical_key) AS canonical
            ) t
            CROSS JOIN LATERAL (
                SELECT (string_to_array(t.display, '/'))[cardinality(string_to_array(t.display, '/'))] AS display_seg,
                       (string_to_array(t.canonical, '/'))[cardinality(string_to_array(t.canonical, '/'))] AS canonical_seg
            ) seg
            CROSS JOIN LATERAL (
                SELECT NULLIF(replace(lower(trim(both ' ' from
                    COALESCE(NULLIF(seg.display_seg, ''), NULLIF(seg.canonical_seg, ''))
                )), '_', '-'), '') AS island_key
            ) k
            WHERE r.owner_user_id = v_owner_id
              AND r.merged_into_id IS NULL
              AND k.island_key IS NOT NULL
        );
        v_usage := ARRAY(SELECT 0 FROM generate_series(1, palette));
        FOR v_i IN SELECT rc.slot FROM repo_colors rc WHERE rc.owner_user_id = v_owner_id AND rc.repo = ANY(v_keys) LOOP
            v_usage[(v_i % palette) + 1] := v_usage[(v_i % palette) + 1] + 1;
        END LOOP;
        FOR v_key IN SELECT DISTINCT unnest(v_keys) AS key ORDER BY 1 LOOP
            v_slot := 0;
            v_min_count := v_usage[1];
            FOR v_i IN 2..palette LOOP
                IF v_usage[v_i] < v_min_count THEN
                    v_slot := v_i - 1;
                    v_min_count := v_usage[v_i];
                END IF;
            END LOOP;
            INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at)
            VALUES (v_owner_id, v_key, v_slot, NULL, 'system', CURRENT_TIMESTAMP)
            ON CONFLICT (owner_user_id, repo) DO NOTHING;
            IF FOUND THEN
                v_usage[v_slot + 1] := v_usage[v_slot + 1] + 1;
            END IF;
        END LOOP;
    END LOOP;
END $$;
