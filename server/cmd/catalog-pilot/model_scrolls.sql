-- Optional companion to model_scrolls.py on the matching gameplay catalog.
-- Run with psql -X after a backup. A collision or missing model aborts all inserts.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL search_path = pg_catalog, public;
LOCK TABLE public.items IN SHARE ROW EXCLUSIVE MODE;
DO $$
DECLARE
    d integer;
    sample public.items%ROWTYPE;
    created public.items%ROWTYPE;
BEGIN
    SELECT * INTO STRICT sample FROM public.items WHERE code_name='ITEM_MODEL_16'
      AND (type_id1,type_id2,type_id3,type_id4)=(3,3,13,8) AND can_use;
    FOREACH d IN ARRAY ARRAY[17,18,21] LOOP
        IF (SELECT count(*) FROM public.items WHERE code_name ~
            ('^ITEM_(CH|EU)_[A-Z]+_11_SET_A_RARE_SWITCH' || d || '$')) <> 16 THEN
            RAISE EXCEPTION 'incomplete model family %',d;
        END IF;
        created := sample;
        created.id := 1900000+d;
        created.code_name := 'ITEM_MODEL_' || d;
        IF EXISTS (SELECT FROM public.items WHERE id=created.id OR code_name=created.code_name) THEN
            RAISE EXCEPTION 'existing model tool or ID collision for %',d;
        END IF;
        INSERT INTO public.items SELECT (created).*;
    END LOOP;
END $$;
COMMIT;
