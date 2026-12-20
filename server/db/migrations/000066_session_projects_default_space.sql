-- Assign existing projects without a space to their owner's default space.
-- Additive, idempotent, single-transaction migration:
--   - ensures every owner of an unspaced project (all_spaces = FALSE and no
--     repository_spaces row) has a default space,
--   - links each unspaced project to its owner's default space.

INSERT INTO spaces (owner_user_id, key, label, is_default)
SELECT DISTINCT r.owner_user_id, 'default', 'Défaut', TRUE
FROM repositories r
WHERE r.all_spaces = FALSE
  AND NOT EXISTS (
      SELECT 1 FROM repository_spaces rs WHERE rs.repository_id = r.id
  )
  AND NOT EXISTS (
      SELECT 1 FROM spaces s WHERE s.owner_user_id = r.owner_user_id AND s.is_default
  )
ON CONFLICT (owner_user_id, key) DO NOTHING;

INSERT INTO repository_spaces (repository_id, space_id)
SELECT r.id, s.id
FROM repositories r
JOIN spaces s
  ON s.owner_user_id = r.owner_user_id
 AND s.is_default = TRUE
WHERE r.all_spaces = FALSE
  AND NOT EXISTS (
      SELECT 1 FROM repository_spaces rs WHERE rs.repository_id = r.id
  )
ON CONFLICT (repository_id, space_id) DO NOTHING;
