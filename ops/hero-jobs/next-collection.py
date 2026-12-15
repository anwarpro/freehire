#!/usr/bin/env python3
"""Choose due sources from existing health; --status is read-only eligibility/lag."""
from pathlib import Path
from datetime import datetime, timezone
import argparse
import hashlib
import json
import os
import re
import subprocess
import time

EMPTY_FINGERPRINT = hashlib.sha256(b'').hexdigest()

def valid(row):
    return bool(re.fullmatch(r'[a-zA-Z0-9_-]+', row['provider'])) and not any(c in row.get('board', '') + row.get('region', '') for c in '\r\n\x00')

def stamp_path(row, state):
    key = hashlib.sha256(f"{row['provider']}\0{row['board']}\0{row['region']}".encode()).hexdigest()
    return state / 'career-pages' / key

def epoch(value):
    if not value:
        return 0
    return datetime.fromisoformat(value.replace('Z', '+00:00')).timestamp()

def schedule(row, state, now):
    stamp = stamp_path(row, state)
    attempted = max(stamp.stat().st_mtime if stamp.exists() else 0, epoch(row.get('last_run_at')))
    success = epoch(row.get('last_success_at'))
    fingerprint = row.get('listing_fingerprint')
    hours = 72 if success and fingerprint == EMPTY_FINGERPRINT else 48 if success and row.get('quiet_streak', 0) >= 2 else 24
    due = success + hours * 3600 if success else epoch(row.get('created_at'))
    reason = 'empty_verified_feed' if hours == 72 else 'unchanged_listing' if hours == 48 else 'active_or_unknown_listing'
    if row.get('consecutive_failures', 0) > 0:
        due = attempted + 3600 if attempted else due
        reason = 'failure_retry'
    limits = [(due, reason), (attempted + 3600 if attempted else 0, 'minimum_retry_interval'),
              (epoch(row.get('cooldown_until')), 'failure_backoff'), (epoch(row.get('quiet_until')), 'quiet_backoff')]
    due, waiting = max(limits, key=lambda v: v[0])
    return dict(interval_hours=hours, next_due_at=datetime.fromtimestamp(due, timezone.utc).isoformat(),
                due=due <= now, overdue_seconds=max(0, int(now - due)), waiting_on=waiting, due_epoch=due)

def providers(rows, enabled):
    return {r['provider'] for r in rows if valid(r) and r['surface'] != 'company-career' and (enabled is None or r['provider'] in enabled)}

def touch(stamp, now):
    stamp.parent.mkdir(parents=True, exist_ok=True)
    stamp.touch()
    os.utime(stamp, (now, now))

def choose(rows, enabled, state, now, lane='mixed'):
    careers = []
    for row in rows:
        if valid(row) and row['surface'] == 'company-career':
            policy = schedule(row, state, now)
            if policy['due']:
                careers.append((policy['due_epoch'], row['provider'], row['board'], row['region'], stamp_path(row, state)))
    general = []
    for name in providers(rows, enabled):
        stamp = state / 'providers' / name
        general.append((stamp.stat().st_mtime if stamp.exists() else 0, name, stamp))
    streak_path = state / 'company-streak'
    try:
        streak = max(0, min(2, int(streak_path.read_text().strip())))
    except (FileNotFoundError, ValueError):
        streak = 0
    if careers and lane != 'general' and (lane == 'company' or not general or streak < 2):
        _, name, board, region, stamp = min(careers)
        result = (name, board, region)
        streak = min(2, streak + 1)
    elif general and lane != 'company':
        _, name, stamp = min(general)
        result = (name, '', '')
        streak = 0
    else:
        return '', '', ''
    touch(stamp, now)
    if lane == 'mixed':
        streak_path.write_text(str(streak) + '\n')
    return result

def load_rows():
    query = """WITH general AS (
      SELECT DISTINCT provider FROM boards WHERE status IN ('active','pending') AND surface<>'company-career'
      UNION SELECT 'facebook' WHERE EXISTS(SELECT 1 FROM facebook_group_sources WHERE enabled)
      UNION SELECT 'linkedin' WHERE EXISTS(SELECT 1 FROM linkedin_feed_sources WHERE enabled)
    ) SELECT COALESCE(json_agg(item),'[]'::json) FROM (
      SELECT json_build_object('provider',provider,'board','','region','','surface','curator') item FROM general
      UNION ALL SELECT json_build_object('id',b.id,'company',b.company,'provider',b.provider,'board',b.board,'region',b.region,'surface',b.surface,
       'created_at',b.created_at,'last_run_at',h.last_run_at,'last_success_at',h.last_success_at,'listing_fingerprint',h.listing_fingerprint,
       'quiet_streak',COALESCE(h.quiet_streak,0),'consecutive_failures',COALESCE(h.consecutive_failures,0),'cooldown_until',h.cooldown_until,'quiet_until',h.quiet_until)
      FROM boards b LEFT JOIN board_health h ON h.provider=b.provider AND lower(h.board)=lower(b.board) AND h.region=b.region
      WHERE b.status IN ('active','pending') AND b.surface='company-career'
    ) t"""
    result = subprocess.run(['docker', 'compose', 'exec', '-T', 'db', 'psql', '-U', 'hire', '-d', 'hire', '-Atc', query], check=True, capture_output=True, text=True)
    return json.loads(result.stdout)

def enabled_providers(root):
    path = root / 'enabled-providers.txt'
    return set(path.read_text().split()) if path.exists() else None

def status(rows, state, now):
    result = []
    for row in rows:
        if valid(row) and row['surface'] == 'company-career':
            policy = schedule(row, state, now)
            policy.pop('due_epoch')
            result.append({**row, **policy})
    return dict(checked_at=datetime.fromtimestamp(now, timezone.utc).isoformat(), sources=result,
                due_sources=sum(r['due'] for r in result), policy='24h active;48h stable;72h proven empty; existing failure/quiet backoff retained',
                note='Eligibility is not a promised start time; lane capacity and upstream duration still apply.')

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--status', action='store_true')
    args = parser.parse_args()
    rows = load_rows()
    if args.status:
        print(json.dumps(status(rows, Path('state'), time.time())))
    else:
        for value in choose(rows, enabled_providers(Path('.')), Path('state'), time.time()):
            print(value)

if __name__ == '__main__':
    main()
