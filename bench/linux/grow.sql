-- Grows the demo's seeded companies to :target live rows, in one statement
-- so that a million rows take seconds:
--
--   psql "$DATABASE_URL" -v target=5000 -f bench/linux/grow.sql
--
-- Each copy of a seeded company gets " 2", " 3"... after its name and slug,
-- and the amenities whose id plus its own is a multiple of three, about
-- three each, as the seeder gives. Both panels read a copy of the result.

SELECT set_config('bench.target', :'target', false);

DO $$
DECLARE
    target  bigint := current_setting('bench.target')::bigint;
    live    bigint;
    need    bigint;
    copies  bigint;
    cols    text;
    picks   text;
    before  bigint;
BEGIN
    SELECT count(*) INTO live FROM companies WHERE deleted_at IS NULL;
    need := target - live;
    IF need <= 0 THEN
        RAISE NOTICE 'companies: % live, nothing to add', live;
        RETURN;
    END IF;
    copies := ceil(need::numeric / live);
    SELECT coalesce(max(id), 0) INTO before FROM companies;

    SELECT string_agg(quote_ident(column_name), ', ' ORDER BY ordinal_position),
           string_agg(CASE column_name
                          WHEN 'name' THEN 'c.name || '' '' || g'
                          WHEN 'slug' THEN 'CASE WHEN c.slug IS NULL THEN NULL ELSE c.slug || ''-'' || g END'
                          ELSE 'c.' || quote_ident(column_name)
                      END, ', ' ORDER BY ordinal_position)
      INTO cols, picks
      FROM information_schema.columns
     WHERE table_schema = current_schema() AND table_name = 'companies' AND column_name <> 'id';

    EXECUTE format(
        'INSERT INTO companies (%s) SELECT %s FROM companies c CROSS JOIN generate_series(2, %s) g '
        'WHERE c.deleted_at IS NULL AND c.id <= %s ORDER BY g, c.id LIMIT %s',
        cols, picks, copies + 1, before, need);

    INSERT INTO amenity_company (company_id, amenity_id)
    SELECT c.id, a.id FROM companies c CROSS JOIN amenities a
     WHERE c.id > before AND (c.id + a.id) % 3 = 0;

    RAISE NOTICE 'companies: % live', target;
END
$$;

ANALYZE;
