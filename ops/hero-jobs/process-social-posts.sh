#!/bin/sh
set -eu
cd /opt/hero-jobs
[ ! -e state/deploying ] || exit 0
exec 9>state/social-intake.lock
flock -n 9 || exit 0
docker compose run --rm -T --no-deps --entrypoint /app/ingest tools facebook-intake
