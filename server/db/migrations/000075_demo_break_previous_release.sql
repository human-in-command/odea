-- Demonstration only, never merged: a migration that the image under test
-- survives and that breaks the release before it, to see step 3 fail.
CREATE OR REPLACE FUNCTION demo_refuse_after_rollback() RETURNS trigger AS $$
BEGIN
    IF NEW.content = 'message written after the rollback' THEN
        RAISE EXCEPTION 'demo: the previous release cannot write any more';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS demo_refuse_after_rollback ON messages;
CREATE TRIGGER demo_refuse_after_rollback BEFORE INSERT ON messages
    FOR EACH ROW EXECUTE FUNCTION demo_refuse_after_rollback();
