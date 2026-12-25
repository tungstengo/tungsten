-- bench/linux/grow.sql for MySQL: grows the demo's seeded companies to
-- @target live rows, with the same names, slugs and amenities.
--
--   (echo "set @target = 1000000;"; cat bench/linux/grow-mysql.sql) | mysql bench

SET SESSION cte_max_recursion_depth = 10000000;
SET SESSION group_concat_max_len = 100000;

SELECT sum(deleted_at IS NULL), max(id) INTO @live, @before FROM companies;
SET @need = @target - @live, @copies = ceil((@target - @live) / @live);

SELECT group_concat('`', column_name, '`' ORDER BY ordinal_position SEPARATOR ', '),
       group_concat(CASE column_name
                        WHEN 'name' THEN 'concat(c.name, '' '', n.g)'
                        WHEN 'slug' THEN 'concat(c.slug, ''-'', n.g)'
                        ELSE concat('c.`', column_name, '`')
                    END ORDER BY ordinal_position SEPARATOR ', ')
  INTO @cols, @picks
  FROM information_schema.columns
 WHERE table_schema = database() AND table_name = 'companies' AND column_name <> 'id';

SET @grow = concat(
    'INSERT INTO companies (', @cols, ') ',
    'WITH RECURSIVE n (g) AS (SELECT 2 UNION ALL SELECT g + 1 FROM n WHERE g <= ', @copies, ') ',
    'SELECT ', @picks, ' FROM n STRAIGHT_JOIN companies c ',
    'WHERE c.deleted_at IS NULL AND c.id <= ', @before, ' LIMIT ', @need);
PREPARE grow FROM @grow;
EXECUTE grow;

INSERT INTO amenity_company (company_id, amenity_id)
SELECT c.id, a.id FROM companies c CROSS JOIN amenities a
 WHERE c.id > @before AND (c.id + a.id) % 3 = 0;

ANALYZE TABLE companies, amenity_company;
SELECT count(*) AS live FROM companies WHERE deleted_at IS NULL;
