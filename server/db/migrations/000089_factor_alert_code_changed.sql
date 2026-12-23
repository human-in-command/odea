-- A change of personal code is a security alert too (GH #2102).
--
-- The stored alert actions only allowed additions and removals: "changed" joins
-- them. No row is rewritten.
--
-- Additive, idempotent, single transaction.
--
-- Going back: the previous version runs on the migrated database as it is.
-- Putting the former check back requires dealing with the "changed" rows first:
--
--   DELETE FROM ui_factor_alerts WHERE action = 'changed';
--   ALTER TABLE ui_factor_alerts DROP CONSTRAINT IF EXISTS ui_factor_alerts_action_check;
--   ALTER TABLE ui_factor_alerts ADD CONSTRAINT ui_factor_alerts_action_check
--       CHECK (action IN ('added', 'removed'));
--   DELETE FROM schema_migrations WHERE version = '000089_factor_alert_code_changed.sql';

ALTER TABLE ui_factor_alerts DROP CONSTRAINT IF EXISTS ui_factor_alerts_action_check;
ALTER TABLE ui_factor_alerts ADD CONSTRAINT ui_factor_alerts_action_check
    CHECK (action IN ('added', 'removed', 'changed'));
