#!/bin/sh
# Drain the durable moderator-requested queue, with bounded cross-company concurrency.
set -eu
cd /opt/hero-jobs
[ ! -e state/deploying ] || exit 0
mkdir -p state logs
exec 9>state/company-discovery.lock
flock -n 9 || exit 0
docker compose run --rm -T --name hero-jobs-company-discovery --memory=512m --memory-swap=768m -e GOMEMLIMIT=384MiB --entrypoint /app/company-careers tools -discover -limit=50 -workers=2
