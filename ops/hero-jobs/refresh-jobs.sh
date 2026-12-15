#!/bin/sh
# Each lane owns its lock: a long general sweep cannot starve due companies.
set -eu
umask 077
cd /opt/hero-jobs
[ ! -e state/deploying ] || exit 0
exec python3 ./refresh-collections.py
