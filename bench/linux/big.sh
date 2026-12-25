#!/usr/bin/env bash
# The large-table measurement on one database: the demo app on ROWS companies
# (a million by default), timed by bench/big.py.
#
#   DB=mysql URL=mysql://root:secret@127.0.0.1:3306/bench bench/linux/big.sh
#   DB=postgres URL=postgres://postgres:secret@127.0.0.1:5432/bench?sslmode=disable bench/linux/big.sh
#   DB=sqlite bench/linux/big.sh
#
# The database must be there and is emptied. GitHub Actions runs it for all
# three from .github/workflows/big.yml. Needs Go, Python and the database's
# own client.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
rows=${ROWS:-1000000}
python=${PYTHON:-python3}
out=${BENCH_OUT:-$root/bench/data/big-$DB}
mkdir -p "$out"
[ "$DB" = sqlite ] && URL="sqlite:$out/bench.sqlite" && rm -f "$out"/bench.sqlite*
my() { # the mysql client on URL's server and database
    local at=${URL#mysql://}
    local who=${at%@*} where=${at#*@}
    local host=${where%%/*}
    MYSQL_PWD=${who#*:} mysql -h "${host%:*}" -P "${host#*:}" -u "${who%:*}" "$@" "${where#*/}"
}

app="$root/bench/data/bench-big"
cd "$root/demo-app"
go build -o "$app" .
APP_KEY=$("$app" key:generate --show)
export APP_KEY DATABASE_URL=$URL SESSION_DRIVER=database CACHE_STORE=database
start=$SECONDS
APP_ENV=local "$app" migrate:fresh --seed --force > "$out/seed.log" 2>&1 || { cat "$out/seed.log"; exit 1; }
case $DB in
mysql) (echo "set @target = $rows;"; cat "$root/bench/linux/grow-mysql.sql") | my --table ;;
postgres) psql "$URL" -q -v target="$rows" -f "$root/bench/linux/grow.sql" && psql "$URL" -q -c 'vacuum analyze' ;;
sqlite) "$python" "$root/bench/linux/grow-sqlite.py" "$out/bench.sqlite" "$rows" ;;
esac
echo "$rows companies in $((SECONDS - start)) s"

APP_ENV=production APP_DEBUG=false APP_URL=http://127.0.0.1:8003 SERVER_PORT=8003 LOG_LEVEL=warning "$app" > "$out/app.log" 2>&1 &
trap 'kill %1 2> /dev/null || true' EXIT
for _ in $(seq 1 60); do curl -sf -o /dev/null http://127.0.0.1:8003/up && break; sleep 1; done
[ "$DB" = mysql ] && my -e 'truncate performance_schema.events_statements_summary_by_digest'
rm -f "$out/table.md"
"$python" "$root/bench/big.py" http://127.0.0.1:8003 "${NAME:-$DB}" --runs "${RUNS:-3}" --out "$out/table.md"
if [ -r "/proc/$!/smaps_rollup" ]; then
    echo "The app's memory after it: $(($(awk '/^Pss:/ { print $2 }' "/proc/$!/smaps_rollup") / 1024)) MB" | tee -a "$out/table.md"
fi
grep -v '^$' "$out/app.log" | tail -20

# MySQL says itself which statements took longest, and how it ran them.
if [ "$DB" = mysql ]; then
    my -N --raw -e "select replace(query_sample_text, '\n', ' ') from performance_schema.events_statements_summary_by_digest
        where schema_name = database() and avg_timer_wait > 100e9 and query_sample_text like 'select%'
        order by avg_timer_wait desc limit 25" > "$out/slow.sql"
    my --table -e "select round(avg_timer_wait / 1e9) avg_ms, round(max_timer_wait / 1e9) max_ms, count_star runs, round(sum_rows_examined / count_star) examined, left(query_sample_text, 260) statement
        from performance_schema.events_statements_summary_by_digest where schema_name = database() and avg_timer_wait > 100e9 order by avg_timer_wait desc limit 25"
    while IFS= read -r sql; do
        echo "--- ${sql:0:400}"
        my --vertical -e "explain format=tree $sql" 2>&1 | tail -n +2 | cut -c1-300 || true
    done < "$out/slow.sql"
fi
