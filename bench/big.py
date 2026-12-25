"""Times the panel's heavy requests on a large table, as a signed-in user's
browser sends them, and prints a Markdown table:

    python bench/big.py http://127.0.0.1:8003 MySQL

"First" comes right after a save by the same user, which makes the counts and
totals it was given out of date, so they are computed; "again" has them from
the cache. Both are medians of --runs rounds. bench/linux/big.sh starts the
demo app on a million companies in each database and runs this.
"""

import argparse
import http.cookiejar
import json
import re
import statistics
import time
import urllib.error
import urllib.parse
import urllib.request

ap = argparse.ArgumentParser()
ap.add_argument('base')
ap.add_argument('name')
ap.add_argument('--runs', type=int, default=3)
ap.add_argument('--out', help='also append the table to this file')
args = ap.parse_args()

opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
token = ''


def call(method, path, body=None, accept='application/json'):
    """Answers (status, seconds, body), after a rate limit's wait if there is one."""
    data = None if body is None else json.dumps(body).encode()
    headers = {'Accept': accept, 'X-CSRF-TOKEN': token, 'Content-Type': 'application/json'}
    while True:
        start = time.perf_counter()
        try:
            with opener.open(urllib.request.Request(args.base + path, method=method, data=data, headers=headers), timeout=900) as res:
                out = res.read()
                return res.status, time.perf_counter() - start, out
        except urllib.error.HTTPError as e:
            out = e.read()
            if e.code != 429:
                return e.code, time.perf_counter() - start, out
            time.sleep(int(e.headers.get('Retry-After') or 5) + 1)


def csrf(path):
    global token
    token = re.search(r'csrf-token" content="([^"]+)"', call('GET', path, accept='text/html')[2].decode()).group(1)


def get(path):
    status, _, out = call('GET', path)
    assert status == 200, (path, status, out[:300])
    return json.loads(out)


csrf('/admin/login')
status, _, out = call('POST', '/admin/api/login', {'email': 'admin@example.com', 'password': 'password'})
assert status == 200, (status, out[:300])
csrf('/admin')

R = '/admin/api/r/companies'
first = get(R)
total = first['total']
one = first['data'][0]['id']
cities = iter(['Berlin', 'London'] * 10000)


def save():
    return call('PATCH', f'{R}/{one}', {'city': next(cities)})


last = -(-total // 25)
# A name that one company has, or a few whose number goes on.
rare = urllib.parse.quote(get(f'{R}?page={last // 2}')['data'][0]['name'])
requests = [
    ('Page 1', R),
    ('Page 10,000', R + '?page=10000'),
    ('Last page', f'{R}?page={last}'),
    ('Sort by name', R + '?sort=name'),
    ('Sort by name, page 10,000', R + '?sort=name&page=10000'),
    ('Sort by employees', R + '?sort=employees'),
    ('Search, many matches', R + '?search=harbour'),
    ('Search, few matches', R + '?search=' + rare),
    ('Search, no match', R + '?search=zzzzzz'),
    ('One filter (city)', R + '?filter[city]=London'),
    ('Three filters at once', R + '?filter[city]=London&filter[published]=1&filter[category_id]=2'),
    ('Tab: delivery', R + '?tab=delivery'),
    ('Tab counts (5 tabs)', R + '/counts'),
    ('Dashboard', '/admin/api/dashboard'),
    ('Widgets', '/admin/api/widgets'),
    ('Ctrl+K search', '/admin/api/search?q=harbour'),
    ('Menu counts', '/admin/api/totals'),
    ("A record's page", f'/admin/api/view/companies/{one}'),
    ("A category's companies", f'{R}?filter[category_id]=1&page=2'),
]


def ms(seconds):
    return f'{seconds * 1000:,.0f} ms' if seconds < 10 else f'{seconds:,.1f} s'


lines = [f'### {args.name}: {total:,} companies', '', '| Request | First | Again | Slowest | Matches |', '| --- | ---: | ---: | ---: | ---: |']
saves = []
for name, path in requests:
    path = path.replace('[', '%5B').replace(']', '%5D')
    fresh, again, bad, matches = [], [], set(), ''
    for _ in range(args.runs):
        code, seconds, _ = save()
        assert code == 200, code
        saves.append(seconds)
        for into in (fresh, again):
            code, seconds, out = call('GET', path)
            into.append(seconds)
            if code != 200:
                bad.add(code)
            elif path.startswith(R + '?'):
                matches = f"{json.loads(out)['total']:,}"
    note = f' **answered {", ".join(map(str, sorted(bad)))}**' if bad else ''
    lines.append(f'| {name}{note} | {ms(statistics.median(fresh))} | {ms(statistics.median(again))} | {ms(max(fresh + again))} | {matches} |')
    print(lines[-1], flush=True)
lines.append(f'| Save one field | {ms(statistics.median(saves))} | | {ms(max(saves))} | |')
status, seconds, out = call('GET', R + '/export')
rows = out.count(b'\n') - 1
lines.append(f'| Export to CSV: {rows:,} rows, {len(out) / 1e6:,.0f} MB{"" if status == 200 else f" **answered {status}**"} | {ms(seconds)} | | | |')
table = '\n'.join(lines) + '\n'
print('\n' + table)
if args.out:
    with open(args.out, 'a', encoding='utf-8') as f:
        f.write(table + '\n')
