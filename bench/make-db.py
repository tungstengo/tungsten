"""Builds the benchmark database both panels read: a copy of the demo's
seeded SQLite database grown to 5,000 live companies (with their amenity
links), then copied once per app so neither waits on the other's locks.

    python bench/make-db.py

Run scripts/admin-demo.ps1 -Fresh once first, so the demo database is
freshly seeded. Writes bench/data/go.sqlite and bench/data/filament.sqlite.
"""

import os
import shutil
import sqlite3

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SOURCE = os.path.join(ROOT, 'demo-app', 'storage', 'database.sqlite')
DATA = os.path.join(ROOT, 'bench', 'data')
TARGET = 5000

os.makedirs(DATA, exist_ok=True)
base = os.path.join(DATA, 'base.sqlite')
shutil.copyfile(SOURCE, base)

db = sqlite3.connect(base)
db.execute('delete from sessions')
cols = [r[1] for r in db.execute('pragma table_info(companies)') if r[1] != 'id']
live = db.execute('select id from companies where deleted_at is null order by id').fetchall()
count = len(live)
copy = 0
while count < TARGET:
    copy += 1
    for (src,) in live:
        if count >= TARGET:
            break
        row = dict(zip(cols, db.execute(f'select {", ".join(cols)} from companies where id = ?', (src,)).fetchone()))
        row['name'] = f"{row['name']} {copy + 1}"
        if row.get('slug'):
            row['slug'] = f"{row['slug']}-{copy + 1}"
        cur = db.execute(f'insert into companies ({", ".join(cols)}) values ({", ".join("?" for _ in cols)})', [row[c] for c in cols])
        db.executemany('insert into amenity_company (company_id, amenity_id) select ?, amenity_id from amenity_company where company_id = ?', [(cur.lastrowid, src)])
        count += 1
db.commit()
db.execute('vacuum')
db.close()

for name in ('go.sqlite', 'filament.sqlite'):
    shutil.copyfile(base, os.path.join(DATA, name))
os.remove(base)
check = sqlite3.connect(os.path.join(DATA, 'go.sqlite'))
print('companies:', check.execute('select count(*) from companies where deleted_at is null').fetchone()[0],
      'amenity links:', check.execute('select count(*) from amenity_company').fetchone()[0])
