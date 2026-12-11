"""Grows the benchmark database to large sizes for the large-data tests:
bench/data/go-100k.sqlite and go-1m.sqlite, built from go.sqlite (5,000
companies, bench/make-db.py) by copying the companies and their amenity
links in doublings, with ids shifted, so every copy keeps its relations.

    python bench/make-big-db.py
"""

import os
import shutil
import sqlite3

DATA = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'data')


def grow(target_rows, name):
    path = os.path.join(DATA, name)
    shutil.copyfile(os.path.join(DATA, 'go.sqlite'), path)
    db = sqlite3.connect(path)
    db.execute('pragma journal_mode = off')
    db.execute('pragma synchronous = off')
    cols = [r[1] for r in db.execute('pragma table_info(companies)') if r[1] not in ('id', 'name', 'slug')]
    n = db.execute('select count(*) from companies').fetchone()[0]
    copy = 0
    while n < target_rows:
        copy += 1
        shift = db.execute('select max(id) from companies').fetchone()[0]
        take = min(n, target_rows - n)
        db.execute(
            f'insert into companies (id, name, slug, {", ".join(cols)}) '
            f"select id + ?, name || ' #' || ?, case when slug is null then null else slug || '-c' || ? end, {', '.join(cols)} "
            f'from companies order by id limit ?',
            (shift, copy, copy, take),
        )
        db.execute(
            'insert into amenity_company (company_id, amenity_id) '
            'select company_id + ?, amenity_id from amenity_company where company_id in (select id from companies order by id limit ?)',
            (shift, take),
        )
        db.commit()
        n = db.execute('select count(*) from companies').fetchone()[0]
        print(f'  {name}: {n:,} companies')
    db.execute('analyze')
    db.commit()
    db.close()


grow(100_000, 'go-100k.sqlite')
grow(1_000_000, 'go-1m.sqlite')
