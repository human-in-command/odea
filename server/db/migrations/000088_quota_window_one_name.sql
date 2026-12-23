-- One name for each quota window (GH #1783).
--
-- A window was stored as "week" or "semaine", "day" or "jour", "month" or
-- "mois", and every read translated it. The former names become the English
-- ones. A current window that an account holds under both names keeps the most
-- recent measure. The history has no unique key: its rows are renamed, none is
-- merged or removed.
--
-- Additive, idempotent, single transaction.
--
-- Going back: the previous version reads the English names, so it runs on the
-- migrated database as it is:
--
--   DELETE FROM schema_migrations WHERE version = '000088_quota_window_one_name.sql';

WITH named AS (
    SELECT id, tool_account_id, scope, measured_at, window_name,
           CASE lower(btrim(window_name, E' \t\r\n'))
               WHEN 'semaine' THEN 'week'
               WHEN 'jour' THEN 'day'
               WHEN 'mois' THEN 'month'
               ELSE window_name
           END AS kept
      FROM quotas
), ranked AS (
    SELECT id, row_number() OVER (
               PARTITION BY tool_account_id, scope, kept
               ORDER BY measured_at DESC, (window_name = kept) DESC, id DESC
           ) AS place
      FROM named
     WHERE kept IN ('week', 'day', 'month')
)
DELETE FROM quotas q USING ranked r WHERE q.id = r.id AND r.place > 1;

UPDATE quotas
   SET window_name = CASE lower(btrim(window_name, E' \t\r\n'))
           WHEN 'semaine' THEN 'week'
           WHEN 'jour' THEN 'day'
           ELSE 'month'
       END
 WHERE lower(btrim(window_name, E' \t\r\n')) IN ('semaine', 'jour', 'mois');

UPDATE quota_history
   SET window_name = CASE lower(btrim(window_name, E' \t\r\n'))
           WHEN 'semaine' THEN 'week'
           WHEN 'jour' THEN 'day'
           ELSE 'month'
       END
 WHERE lower(btrim(window_name, E' \t\r\n')) IN ('semaine', 'jour', 'mois');
