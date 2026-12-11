-- Adds :count copies of the demo's admin, bench1@example.com and on, with
-- the same role and password, so each user of the load test signs in as
-- someone of their own:
--
--   psql "$DATABASE_URL" -v count=100 -f bench/linux/users.sql

SELECT set_config('bench.users', :'count', false);

DO $$
DECLARE
    n     int := current_setting('bench.users')::int;
    cols  text;
    picks text;
BEGIN
    SELECT string_agg(quote_ident(column_name), ', ' ORDER BY ordinal_position),
           string_agg(CASE column_name
                          WHEN 'name' THEN '''Bench user '' || g'
                          WHEN 'email' THEN '''bench'' || g || ''@example.com'''
                          WHEN 'remember_token' THEN 'NULL'
                          ELSE 'u.' || quote_ident(column_name)
                      END, ', ' ORDER BY ordinal_position)
      INTO cols, picks
      FROM information_schema.columns
     WHERE table_schema = current_schema() AND table_name = 'users' AND column_name <> 'id';

    EXECUTE format(
        'INSERT INTO users (%s) SELECT %s FROM users u CROSS JOIN generate_series(1, %s) g WHERE u.email = %L',
        cols, picks, n, 'admin@example.com');
    RAISE NOTICE 'users: % added', n;
END
$$;
