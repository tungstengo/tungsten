#!/usr/bin/env bash
# The Linux benchmark, end to end: the same PostgreSQL data for three
# servers, one after another on the same machine, each measured in a
# headless Chrome (bench/measure.mjs), under load with k6 (bench/load.js)
# and for its memory after the load.
#
#   go        Tungsten: the demo app's binary
#   filament  Filament 5: nginx and a PHP-FPM pool with opcache
#   octane    Filament 5 on Laravel Octane with FrankenPHP
#
# GitHub Actions runs it from .github/workflows/bench.yml. Locally it needs
# Go, PHP 8.5 with composer, php-fpm and phpredis, nginx, Node, Chrome, k6,
# psql, a PostgreSQL server and Redis:
#
#   PG=postgres://postgres:secret@127.0.0.1:5432 ROWS=5000 bench/linux/run.sh
#
# Results land in BENCH_OUT (default bench/data/linux); bench/report.mjs
# turns them into a table.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
rows=${ROWS:-5000}
vus_list=${VUS:-"1 10 50 100"}
duration=${DURATION:-20s}
pg=${PG:-postgres://postgres:secret@127.0.0.1:5432}
# Sessions and caches of both panels, as most production apps keep them.
redis=${REDIS:-127.0.0.1:6379}
out=${BENCH_OUT:-$root/bench/data/linux}
targets=${TARGETS:-"go filament octane"}
export BENCH_OUT=$out RUNS=${RUNS:-15}
mkdir -p "$out"

group() { echo "::group::$*"; }
endgroup() { echo "::endgroup::"; }

# rss_mb prints the memory, in MB, of every process whose command line
# matches $1: the proportional set size (Pss), which counts memory shared
# between processes, such as PHP-FPM workers' opcache, once in all rather
# than once per process.
rss_mb() {
    local pid kb=0 pss
    for pid in $(pgrep -f "$1"); do
        pss=$(sudo awk '/^Pss:/ { print $2 }' "/proc/$pid/smaps_rollup" 2> /dev/null || echo 0)
        kb=$((kb + ${pss:-0}))
    done
    echo $((kb / 1024))
}

wait_up() {
    for _ in $(seq 1 120); do
        if curl -sf -o /dev/null "$1"; then return 0; fi
        sleep 1
    done
    echo "$1 did not answer" >&2
    return 1
}

# measure signs in with a browser, times the scenarios, then loads the panel
# with each number of users in turn, and records the memory after.
measure() {
    local name=$1 base=$2 processes=$3
    node "$root/bench/measure.mjs" "$name"
    for vus in $vus_list; do
        echo "k6: $name, $vus users, $duration"
        k6 run --quiet -e TARGET="$name" -e BASE="$base" -e IDS="$ids" \
            -e VUS="$vus" -e DURATION="$duration" --summary-export "$out/$name-load-$vus.json" "$root/bench/load.js" > /dev/null
    done
    local mb=0 pattern
    for pattern in $processes; do mb=$((mb + $(rss_mb "$pattern"))); done
    echo "{\"rss_mb\": $mb}" > "$out/$name-memory.json"
    echo "$name: $mb MB (Pss) after the load"
}

group "Data: $rows companies on PostgreSQL"
psql "$pg/postgres" -q -c "drop database if exists go_bench with (force)" -c "drop database if exists filament_bench with (force)" -c "create database go_bench"
app="$root/bench/data/bench-app"
mkdir -p "$root/bench/data"
(cd "$root/demo-app" && go build -o "$app" .)
(cd "$root/demo-app" && DATABASE_URL="$pg/go_bench?sslmode=disable" APP_ENV=local APP_KEY="$("$app" key:generate --show)" "$app" migrate:fresh --seed --force)
psql "$pg/go_bench" -q -v target="$rows" -f "$root/bench/linux/grow.sql"
# A user of its own for each user of the load test.
max_vus=$(echo "$vus_list" | tr ' ' '\n' | sort -n | tail -1)
psql "$pg/go_bench" -q -v count="$max_vus" -f "$root/bench/linux/users.sql"
psql "$pg/postgres" -q -c "create database filament_bench template go_bench"
# The edit pages the load test opens and saves: live companies both panels show.
ids=$(psql "$pg/go_bench" -tAc "select string_agg(id::text, ',') from (select id from companies where deleted_at is null order by id limit 100) s")
echo "{\"rows\": $rows, \"cpus\": $(nproc), \"duration\": \"$duration\", \"vus\": \"$vus_list\", \"go\": \"$(go version | awk '{print $3}')\", \"php\": \"$(php -r 'echo PHP_VERSION;')\", \"cpu\": \"$(awk -F': ' '/model name/ { print $2; exit }' /proc/cpuinfo)\", \"filament\": \"$(php -r 'foreach (json_decode(file_get_contents($argv[1]))->packages as $p) if ($p->name === "filament/filament") echo $p->version;' "$root/bench/filament/composer.lock")\", \"commit\": \"$(git -C "$root" rev-parse --short HEAD)\"}" > "$out/setup.json"
endgroup

if [[ " $targets " == *" go "* ]]; then
    group "Tungsten"
    cd "$root/demo-app"
    # TRUST_PROXY: the load test's users each come from an address of their
    # own (X-Forwarded-For), which the Filament app trusts as well.
    env APP_ENV=production APP_DEBUG=false APP_KEY="$("$app" key:generate --show)" APP_URL=http://127.0.0.1:8001 \
        SERVER_PORT=8001 DATABASE_URL="$pg/go_bench?sslmode=disable" SESSION_DRIVER=redis CACHE_STORE=redis \
        REDIS_URL="redis://$redis" LOG_LEVEL=warning TRUST_PROXY=true \
        "$app" > /tmp/bench-go.log 2>&1 &
    go_pid=$!
    wait_up http://127.0.0.1:8001/up
    measure go http://127.0.0.1:8001/admin "bench-app"
    kill "$go_pid"
    endgroup
fi

filament="$root/bench/filament"
filament_env() { # $1: the port
    cat > "$filament/.env" << EOF
APP_NAME=Filament
APP_ENV=production
APP_DEBUG=false
APP_KEY=
APP_URL=http://127.0.0.1:$1
DB_CONNECTION=pgsql
DB_HOST=127.0.0.1
DB_PORT=5432
DB_DATABASE=filament_bench
DB_USERNAME=postgres
DB_PASSWORD=$(echo "$pg" | sed -E 's#^[a-z]+://[^:]+:([^@]*)@.*#\1#')
SESSION_DRIVER=redis
CACHE_STORE=redis
REDIS_CLIENT=phpredis
REDIS_HOST=${redis%:*}
REDIS_PORT=${redis#*:}
QUEUE_CONNECTION=sync
LOG_CHANNEL=single
LOG_LEVEL=warning
EOF
    (cd "$filament" && php artisan key:generate --force -q && php artisan optimize -q && php artisan filament:optimize -q)
}

if [[ " $targets " == *" filament "* || " $targets " == *" octane "* ]]; then
    group "Filament: composer install"
    # Folders git leaves out, which Laravel writes to.
    mkdir -p "$filament"/storage/framework/{cache/data,sessions,views} "$filament"/storage/logs "$filament"/bootstrap/cache
    (cd "$filament" && composer install --no-dev --optimize-autoloader --no-interaction --no-progress)
    # The demo's logos, as Filament's public disk.
    ln -sfn "$root/demo-app/storage/app/public" "$filament/public/storage"
    endgroup
fi

if [[ " $targets " == *" filament "* ]]; then
    group "Filament on nginx and PHP-FPM"
    filament_env 8002
    fpm=$(ls /usr/sbin/php-fpm* 2> /dev/null | sort -V | tail -1)
    if [ -z "$fpm" ]; then
        sudo apt-get install -y -q "php$(php -r 'echo PHP_MAJOR_VERSION.".".PHP_MINOR_VERSION;')-fpm"
        fpm=$(ls /usr/sbin/php-fpm* | sort -V | tail -1)
    fi
    "$fpm" -y "$root/bench/linux/fpm.conf"
    sed "s#__ROOT__#$root#" "$root/bench/linux/nginx.conf" > /tmp/bench-nginx.conf
    nginx -p /tmp -e /tmp/bench-nginx-error.log -c /tmp/bench-nginx.conf
    wait_up http://127.0.0.1:8002/up
    measure filament http://127.0.0.1:8002/admin "php-fpm nginx:"
    nginx -p /tmp -e /tmp/bench-nginx-error.log -c /tmp/bench-nginx.conf -s stop
    kill "$(cat /tmp/bench-fpm.pid)"
    endgroup
fi

if [[ " $targets " == *" octane "* ]]; then
    group "Filament on Octane (FrankenPHP)"
    # Octane downloads FrankenPHP from GitHub's API, which limits requests
    # without a token; with gh and a token the binary comes first, and
    # octane:install finds it.
    if command -v gh > /dev/null && [ -n "${GH_TOKEN:-}" ]; then
        gh release download --repo php/frankenphp --pattern 'frankenphp-linux-x86_64' --output "$filament/frankenphp" --clobber
        chmod +x "$filament/frankenphp"
    fi
    (cd "$filament" && composer require laravel/octane --update-no-dev --no-interaction --no-progress \
        && php artisan octane:install --server=frankenphp --no-interaction)
    filament_env 8003
    (cd "$filament" && php artisan octane:start --server=frankenphp --host=127.0.0.1 --port=8003 \
        --workers="$(nproc)" --max-requests=1000 > /tmp/bench-octane.log 2>&1) &
    octane_pid=$!
    wait_up http://127.0.0.1:8003/up
    measure octane http://127.0.0.1:8003/admin "frankenphp"
    pkill -f frankenphp || true
    kill "$octane_pid" 2> /dev/null || true
    endgroup
fi

node "$root/bench/report.mjs" "$out"
