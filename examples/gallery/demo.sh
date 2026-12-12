#!/bin/sh
# The hosted demo's entrypoint (see Dockerfile). Every start makes a new key
# and a freshly seeded database, then serves for an hour and exits; the
# platform starts it again, so whatever visitors changed is gone within the
# hour. Settings come from the platform's variables (APP_URL, APP_ENV...),
# which take precedence over .env.
set -e
cd /app
cp .env.example .env
mkdir -p storage
./gallery key:generate
./gallery migrate:fresh --seed --force
export SERVER_HOST=0.0.0.0 DEMO=true
export SERVER_PORT="${PORT:-8020}"
exec timeout -s TERM "${DEMO_RESET_SECONDS:-3600}" ./gallery
