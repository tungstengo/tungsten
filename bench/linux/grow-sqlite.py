"""bench/linux/grow.sql for SQLite: grows the demo's seeded companies to a
number of live rows, with the same names, slugs and amenities.

    python bench/linux/grow-sqlite.py bench.sqlite 1000000
"""

import sqlite3
import sys

db = sqlite3.connect(sys.argv[1])
target = int(sys.argv[2])
db.execute('pragma synchronous = off')
live, before = db.execute('select sum(deleted_at is null), max(id) from companies').fetchone()
need = target - live
names = [r[1] for r in db.execute('pragma table_info(companies)') if r[1] != 'id']
picks = [{'name': "c.name || ' ' || n.g", 'slug': "c.slug || '-' || n.g"}.get(n, f'c."{n}"') for n in names]
cols = ', '.join(f'"{n}"' for n in names)
db.execute(
    f'with recursive n (g) as (select 2 union all select g + 1 from n where g <= ?) '
    f'insert into companies ({cols}) select {", ".join(picks)} from n cross join companies c '
    'where c.deleted_at is null and c.id <= ? limit ?',
    (-(-need // live), before, need),
)
db.execute(
    'insert into amenity_company (company_id, amenity_id) '
    'select c.id, a.id from companies c cross join amenities a where c.id > ? and (c.id + a.id) % 3 = 0',
    (before,),
)
db.execute('analyze')
db.commit()
print(db.execute('select count(*) from companies where deleted_at is null').fetchone()[0], 'live')
