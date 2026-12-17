-- Operator-only. Run psql -X from the -gameplay output directory against
-- a fresh, disposable local restore. No client or server may use this copy.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path = pg_catalog, public;
DO $$
BEGIN
    IF current_database() <> 'opensro_rehearsal' OR inet_server_addr() IS NOT NULL THEN
        RAISE EXCEPTION 'requires a local Unix socket and the opensro_rehearsal database';
    END IF;
END $$;

-- A second pass on the same restore must fail before changing any row.
CREATE SCHEMA catalog_trial;
CREATE TABLE catalog_trial.ids (
    namespace text NOT NULL, source_id bigint NOT NULL CHECK (source_id BETWEEN 1 AND 1048575),
    code text, target bigint NOT NULL CHECK (target BETWEEN 1 AND 2097151),
    kind text NOT NULL, reused boolean, changed text,
    PRIMARY KEY (namespace,source_id), UNIQUE (namespace,target),
    CHECK (namespace <> 'teleportdata' OR target <= 65535)
);
\copy catalog_trial.ids FROM 'catalog-ids.csv' WITH (FORMAT csv, HEADER)
CREATE UNIQUE INDEX object_targets ON catalog_trial.ids(target)
    WHERE namespace IN ('itemdata','characterdata','teleportbuilding');
CREATE UNIQUE INDEX object_sources ON catalog_trial.ids(source_id)
    WHERE namespace IN ('itemdata','characterdata','teleportbuilding');
ANALYZE catalog_trial.ids;

-- A stale source database can contain the same numbers with other meanings.
-- Check both directions before applying the first mapping.
DO $$
BEGIN
    IF EXISTS (
        SELECT FROM (
            SELECT 'itemdata' AS namespace,id,code_name AS code FROM items
            UNION ALL SELECT 'skilldata',id,basic_code FROM skills
        ) src FULL JOIN (
            SELECT namespace,source_id AS id,code FROM catalog_trial.ids
            WHERE namespace IN ('itemdata','skilldata')
        ) m USING (namespace,id,code)
        WHERE src.id IS NULL OR m.id IS NULL
    ) THEN
        RAISE EXCEPTION 'source item or skill identity mismatch';
    END IF;
END $$;

-- Only rows with a parsed summon tuple can change parameter words.
CREATE TABLE catalog_trial.summons (
    source_id bigint PRIMARY KEY, before_words text NOT NULL, after_words text NOT NULL
);
\copy catalog_trial.summons FROM 'summons.csv' WITH (FORMAT csv, HEADER)
-- Compare only model slots. The server can carry different spawn counts
-- from the client. Copying a whole parameter block changes gameplay.
DO $$
DECLARE
    r record;
    original text[];
    projected text[];
    current_words text[];
    expected text;
    first_word int;
    slot int;
BEGIN
    FOR r IN SELECT m.*,s.param_words FROM catalog_trial.summons m
             LEFT JOIN skills s ON s.id=m.source_id LOOP
        original := string_to_array(r.before_words,' ');
        projected := string_to_array(r.after_words,' ');
        current_words := string_to_array(r.param_words,' ');
        -- The ssou terminator is followed by nine four-word tuples.
        first_word := array_position(original,'1936945013');
        IF first_word IS NULL OR current_words[first_word] IS DISTINCT FROM original[first_word] THEN
            RAISE EXCEPTION 'summon opcode mismatch for %',r.source_id;
        END IF;
        FOR slot IN first_word+1..first_word+33 BY 4 LOOP
            IF coalesce(original[slot],'0') IS DISTINCT FROM coalesce(current_words[slot],'0') THEN
                RAISE EXCEPTION 'summon model mismatch for %',r.source_id;
            END IF;
            IF coalesce(original[slot],'0')='0' THEN CONTINUE; END IF;
            SELECT target::text INTO expected FROM catalog_trial.ids
                WHERE namespace='characterdata' AND source_id=original[slot]::bigint;
            IF coalesce(expected,'0') <> coalesce(projected[slot],'0') THEN
                RAISE EXCEPTION 'summon target mismatch for %',r.source_id;
            END IF;
            current_words[slot] := coalesce(expected,'0');
        END LOOP;
        UPDATE skills SET param_words=array_to_string(current_words,' ') WHERE id=r.source_id;
    END LOOP;
END $$;

CREATE TABLE catalog_trial.audit (
    relation_name text, column_name text, namespace text, matched bigint, moved bigint,
    PRIMARY KEY (relation_name,column_name)
);
CREATE TABLE catalog_trial.gaps (
    relation_name text, column_name text, source_id bigint, affected bigint, placeholder bigint,
    PRIMARY KEY (relation_name,column_name,source_id)
);

-- Every assignment reads an original number. Stage moved values in a
-- disjoint range so a swap works under immediate unique constraints.
-- The predicates below only come from this file, never from pack data.
CREATE FUNCTION catalog_trial.remap(rel text, col text, ns text, predicate text DEFAULT 'true')
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    matched bigint;
    moved bigint;
    changed bigint;
    bad record;
    placeholder bigint;
    original_count bigint;
    final_count bigint;
BEGIN
    EXECUTE format('LOCK TABLE public.%I IN ACCESS EXCLUSIVE MODE',rel);
    EXECUTE format('SELECT count(*) FROM public.%I',rel) INTO original_count;
    FOR bad IN EXECUTE format(
        'SELECT t.%1$I AS id,count(*) AS n FROM public.%2$I t
         LEFT JOIN catalog_trial.ids m ON m.namespace=$1 AND m.source_id=t.%1$I
         WHERE (%3$s) AND t.%1$I<>0 AND m.target IS NULL GROUP BY 1',col,rel,predicate) USING ns
    LOOP
        IF bad.id NOT BETWEEN 1 AND 1048575 THEN
            RAISE EXCEPTION 'out-of-range %.% reference %',rel,col,bad.id;
        END IF;
        IF rel='skills' AND col='basic_chain_code' THEN
            placeholder := 0;
        ELSIF rel='inventory_slots' AND col='item_id' THEN
            -- Preserve the slot and all its attributes without letting a
            -- recycled ID turn an unknown item into an unrelated real one.
            placeholder := 2097152 + bad.id;
        ELSE
            RAISE EXCEPTION 'unknown %.% reference %',rel,col,bad.id;
        END IF;
        INSERT INTO catalog_trial.gaps VALUES(rel,col,bad.id,bad.n,placeholder);
        EXECUTE format('UPDATE public.%I SET %I=$1 WHERE %I=$2',rel,col,col)
            USING placeholder,bad.id;
    END LOOP;
    EXECUTE format('SELECT count(*),count(*) FILTER (WHERE m.source_id<>m.target)
        FROM public.%1$I t JOIN catalog_trial.ids m ON t.%2$I=m.source_id AND m.namespace=$1
        WHERE (%3$s)',rel,col,predicate) INTO matched,moved USING ns;
    EXECUTE format('UPDATE public.%1$I t SET %2$I=m.target+4194304
        FROM catalog_trial.ids m WHERE m.namespace=$1 AND m.source_id=t.%2$I
        AND m.target<>m.source_id AND (%3$s)',rel,col,predicate) USING ns;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed<>moved THEN RAISE EXCEPTION 'incomplete mapping of %.%',rel,col; END IF;
    EXECUTE format('UPDATE public.%1$I t SET %2$I=t.%2$I-4194304
        WHERE t.%2$I>=4194304 AND (%3$s)',rel,col,predicate);
    GET DIAGNOSTICS changed = ROW_COUNT;
    EXECUTE format('SELECT count(*) FROM public.%I',rel) INTO final_count;
    IF changed<>moved OR original_count<>final_count THEN
        RAISE EXCEPTION 'incomplete rekey of %.%',rel,col;
    END IF;
    INSERT INTO catalog_trial.audit VALUES(rel,col,ns,matched,moved);
END $$;

DO $$
DECLARE rel text;
BEGIN
    PERFORM catalog_trial.remap('items','id','itemdata');
    PERFORM catalog_trial.remap('skills','id','skilldata');
    PERFORM catalog_trial.remap('skills','basic_chain_code','skilldata');
    FOREACH rel IN ARRAY ARRAY['group_id','req_learn_skill1','req_learn_skill2','req_learn_skill3'] LOOP
        PERFORM catalog_trial.remap('skills',rel,'skillgroup');
    END LOOP;
    PERFORM catalog_trial.remap('character_skills','skill_id','skilldata');
    PERFORM catalog_trial.remap('skill_jobs','skill_id','skilldata');
    PERFORM catalog_trial.remap('characters','ref_obj_id','characterdata');
    PERFORM catalog_trial.remap('characters','stall_decoration','itemdata');
    PERFORM catalog_trial.remap('characters','appointed_teleport','teleportbuilding');
    PERFORM catalog_trial.remap('char_cos','ref_char_id','characterdata');
    PERFORM catalog_trial.remap('academy_members','ref_obj_id','characterdata');
    PERFORM catalog_trial.remap('letters','sender_ref_obj_id','characterdata');
    PERFORM catalog_trial.remap('monster_drops','monster_id','characterdata');
    FOREACH rel IN ARRAY ARRAY['inventory_slots','cos_inventory','account_storage_slots',
            'avatar_inventory_slots','equipment_slots','guild_storage_slots'] LOOP
        PERFORM catalog_trial.remap(rel,'item_id','itemdata');
        PERFORM catalog_trial.remap(rel,'model_item_id','itemdata');
    END LOOP;
    FOREACH rel IN ARRAY ARRAY['storage_slots','skill_jobs','mall_chest','mall_chest_log',
            'drop_group_entries','stall_sales'] LOOP
        PERFORM catalog_trial.remap(rel,'item_id','itemdata');
    END LOOP;
    -- Premium, composite grants and item cooldowns use different keys.
    -- A UQL1 grant's reference is a quest. Type 12 holds a world group.
    IF EXISTS (SELECT FROM char_timed_job WHERE job_type NOT IN (2,3,5,6,12)
               OR (job_type=5 AND sub NOT IN ('UIL1','BFI1','UQL1'))) THEN
        RAISE EXCEPTION 'unreviewed timed job kind';
    END IF;
    PERFORM catalog_trial.remap('char_timed_job','ref_id','itemdata',
        $condition$t.job_type IN (3,6) OR (t.job_type=5 AND t.sub IN ('UIL1','BFI1'))$condition$);
    PERFORM catalog_trial.remap('char_timed_job','key_id','itemdata','t.job_type IN (3,5)');
END $$;
DROP FUNCTION catalog_trial.remap(text,text,text,text);
SELECT namespace,sum(matched) AS mapped,sum(moved) AS changed FROM catalog_trial.audit GROUP BY 1 ORDER BY 1;
TABLE catalog_trial.gaps;
COMMIT;
