-- The French keys an older connector wrote in the four JSONB `capabilities`
-- columns (machines, tool_accounts, installations, sessions) become the English
-- ones; the server no longer reads the French names (#1712).
--
-- The rename follows the shape of the document, never a blind walk: the keys of
-- an object such as `machines` or `present` are data (a machine name, a
-- capability name) and are left as they are. No row is deleted and no value
-- changes. When an object already holds the English key with a value, that value
-- wins over the French one.
--
-- Additive, single-transaction safe, idempotent: a row is written only when the
-- rewrite differs from what is stored. There is no automatic way back.

-- Renames keys of one object; pairs is a flat list: old, new, old, new...
CREATE OR REPLACE FUNCTION pg_temp.rename_keys(j jsonb, pairs text[]) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $f$
BEGIN
    IF jsonb_typeof(j) IS DISTINCT FROM 'object' THEN
        RETURN j;
    END IF;
    FOR i IN 1 .. array_length(pairs, 1) BY 2 LOOP
        IF j ? pairs[i] THEN
            IF COALESCE(jsonb_typeof(j -> pairs[i + 1]), 'null') = 'null' THEN
                j := (j - pairs[i]) || jsonb_build_object(pairs[i + 1], j -> pairs[i]);
            ELSE
                j := j - pairs[i];
            END IF;
        END IF;
    END LOOP;
    RETURN j;
END
$f$;

-- Renames the keys of every object of an array.
CREATE OR REPLACE FUNCTION pg_temp.rename_items(j jsonb, pairs text[]) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $f$
    SELECT CASE WHEN jsonb_typeof(j) = 'array' THEN
        COALESCE((SELECT jsonb_agg(pg_temp.rename_keys(a.value, pairs) ORDER BY a.ord)
                    FROM jsonb_array_elements(j) WITH ORDINALITY AS a(value, ord)), '[]'::jsonb)
    ELSE j END
$f$;

-- Renames the keys of every value of an object, keeping its own keys.
CREATE OR REPLACE FUNCTION pg_temp.rename_values(j jsonb, pairs text[]) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $f$
    SELECT CASE WHEN jsonb_typeof(j) = 'object' THEN
        COALESCE((SELECT jsonb_object_agg(e.key, pg_temp.rename_keys(e.value, pairs))
                    FROM jsonb_each(j) AS e), '{}'::jsonb)
    ELSE j END
$f$;

-- A declaration block: the present and missing capabilities and who declared them.
CREATE OR REPLACE FUNCTION pg_temp.english_block(j jsonb) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $f$
BEGIN
    IF jsonb_typeof(j) IS DISTINCT FROM 'object' THEN
        RETURN j;
    END IF;
    j := pg_temp.rename_keys(j, ARRAY[
        'presentes', 'present', 'absentes', 'missing', 'outil', 'tool',
        'declare_le', 'declared_at', 'contrat', 'contract', 'etat', 'state']);
    IF j ? 'present' THEN
        j := jsonb_set(j, '{present}', pg_temp.rename_values(j -> 'present', ARRAY['fiabilite', 'reliability']));
    END IF;
    RETURN j;
END
$f$;

CREATE OR REPLACE FUNCTION pg_temp.english_capabilities(j jsonb) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $f$
DECLARE
    inv jsonb;
BEGIN
    IF jsonb_typeof(j) IS DISTINCT FROM 'object' THEN
        RETURN j;
    END IF;

    -- Machines of an account: both objects are merged, an English entry wins.
    IF jsonb_typeof(j -> 'postes') = 'object' AND jsonb_typeof(j -> 'machines') = 'object' THEN
        j := jsonb_set(j - 'postes', '{machines}', (j -> 'postes') || (j -> 'machines'));
    END IF;

    j := pg_temp.english_block(j);
    j := pg_temp.rename_keys(j, ARRAY[
        'postes', 'machines', 'poste', 'host', 'provider_libelle', 'provider_label',
        'recul', 'backoff', 'principale', 'main', 'connecteur', 'connector',
        'racines', 'roots', 'modeles', 'models', 'depots', 'repositories',
        'depots_detail', 'repositories_detail', 'ecarts', 'gaps', 'perimes', 'stale',
        'identifiant', 'identifier', 'inventaire', 'inventory']);

    IF j ? 'host' THEN
        j := jsonb_set(j, '{host}', pg_temp.english_capabilities(j -> 'host'));
    END IF;
    IF j ? 'machine' THEN
        j := jsonb_set(j, '{machine}', pg_temp.english_block(j -> 'machine'));
    END IF;
    IF j ? 'machines' THEN
        j := jsonb_set(j, '{machines}', pg_temp.rename_values(j -> 'machines', ARRAY[
            'outils', 'tools', 'cle', 'key', 'etat', 'state', 'vu_le', 'seen_at', 'erreur', 'error']));
    END IF;
    IF j ? 'backoff' THEN
        j := jsonb_set(j, '{backoff}', pg_temp.rename_keys(j -> 'backoff', ARRAY['jusqua', 'until']));
    END IF;
    IF j ? 'connector' THEN
        j := jsonb_set(j, '{connector}', pg_temp.rename_keys(j -> 'connector', ARRAY['empreinte', 'fingerprint']));
    END IF;
    IF jsonb_typeof(j -> 'inventory') = 'object' THEN
        inv := pg_temp.rename_keys(j -> 'inventory', ARRAY['outils', 'tools', 'racines', 'roots', 'comptes', 'accounts']);
        IF inv ? 'tools' THEN
            inv := jsonb_set(inv, '{tools}', pg_temp.rename_items(inv -> 'tools', ARRAY[
                'outil', 'tool', 'installe', 'installed', 'etat', 'state']));
        END IF;
        IF inv ? 'roots' THEN
            inv := jsonb_set(inv, '{roots}', pg_temp.rename_items(inv -> 'roots', ARRAY['chemin', 'path', 'etat', 'state']));
        END IF;
        IF inv ? 'accounts' THEN
            inv := jsonb_set(inv, '{accounts}', pg_temp.rename_items(inv -> 'accounts', ARRAY[
                'fournisseur', 'provider', 'libelle', 'label', 'etat', 'state',
                'identifiant_stable', 'stable_identifier']));
        END IF;
        j := jsonb_set(j, '{inventory}', inv);
    END IF;
    IF j ? 'models' THEN
        j := jsonb_set(j, '{models}', pg_temp.rename_items(j -> 'models', ARRAY['fenetre', 'window', 'defaut', 'default']));
    END IF;
    IF j ? 'repositories' THEN
        j := jsonb_set(j, '{repositories}', pg_temp.rename_items(j -> 'repositories', ARRAY[
            'chemin', 'path', 'nom', 'name', 'a_approuver', 'needs_approval']));
    END IF;
    IF j ? 'repositories_detail' THEN
        j := jsonb_set(j, '{repositories_detail}', pg_temp.rename_items(j -> 'repositories_detail', ARRAY[
            'chemin', 'path', 'nom', 'name', 'a_approuver', 'needs_approval']));
    END IF;
    IF j ? 'gaps' THEN
        j := jsonb_set(j, '{gaps}', pg_temp.rename_items(j -> 'gaps', ARRAY[
            'consigne', 'instruction', 'lecture', 'reading', 'quand', 'when']));
    END IF;
    IF j ? 'stale' THEN
        j := jsonb_set(j, '{stale}', pg_temp.rename_items(j -> 'stale', ARRAY[
            'genre', 'kind', 'chemin', 'path', 'depot', 'repository', 'lignes', 'lines', 'motifs', 'reasons']));
    END IF;
    RETURN j;
END
$f$;

UPDATE machines
   SET capabilities = pg_temp.english_capabilities(capabilities)
 WHERE capabilities IS DISTINCT FROM pg_temp.english_capabilities(capabilities);

UPDATE tool_accounts
   SET capabilities = pg_temp.english_capabilities(capabilities)
 WHERE capabilities IS DISTINCT FROM pg_temp.english_capabilities(capabilities);

UPDATE installations
   SET capabilities = pg_temp.english_capabilities(capabilities)
 WHERE capabilities IS DISTINCT FROM pg_temp.english_capabilities(capabilities);

UPDATE sessions
   SET capabilities = pg_temp.english_capabilities(capabilities)
 WHERE capabilities IS DISTINCT FROM pg_temp.english_capabilities(capabilities);

DROP FUNCTION IF EXISTS pg_temp.english_capabilities(jsonb);
DROP FUNCTION IF EXISTS pg_temp.english_block(jsonb);
DROP FUNCTION IF EXISTS pg_temp.rename_values(jsonb, text[]);
DROP FUNCTION IF EXISTS pg_temp.rename_items(jsonb, text[]);
DROP FUNCTION IF EXISTS pg_temp.rename_keys(jsonb, text[]);
