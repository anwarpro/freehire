#!/usr/bin/env python3
"""Run one general worker and one independent managed-company lane at most."""
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
import fcntl
import hashlib
import importlib.util
import json
import os
import subprocess
import time

spec = importlib.util.spec_from_file_location('company_schedule', Path(__file__).with_name('next-collection.py'))
schedule = importlib.util.module_from_spec(spec)
spec.loader.exec_module(schedule)

def acquire(path):
    path.parent.mkdir(parents=True, exist_ok=True)
    stream = path.open('a')
    try:
        fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        stream.close()
        return None
    return stream

def running(name, root):
    result = subprocess.run(['docker', 'inspect', '--format', '{{.State.Running}}', name], cwd=root, capture_output=True, text=True)
    return result.returncode == 0 and result.stdout.strip() == 'true'

def run_target(root, selection, lane, execute=subprocess.run):
    provider, board, region = selection
    name = 'hero-jobs-company-collector' if lane == 'company' else 'hero-jobs-collector'
    timeout, reserve, memory = ('180', '30', '500MiB') if board else ('1200', '120', '900MiB')
    args = ['docker', 'compose', 'run', '--rm', '-T', '--name', name,
            '-e', 'GOMEMLIMIT=' + memory, '-e', 'INGEST_RUN_TIMEOUT_SECONDS=' + timeout,
            '-e', 'INGEST_SWEEP_RESERVE_SECONDS=' + reserve, '--entrypoint', '/app/ingest', 'tools', provider]
    if board:
        args += ['--board=' + board, '--region=' + region]
    else:
        args += ['--exclude-company-careers']
    suffix = '-' + hashlib.sha256(f'{board}\n{region}'.encode()).hexdigest()[:16] if board else ''
    log = root / 'logs' / f'collect-{provider}{suffix}.log'
    with log.open('w') as output:
        result = execute(args, cwd=root, stdout=output, stderr=subprocess.STDOUT)
    row = dict(finished_at=time.time(), provider=provider, board=board, region=region, lane=lane, exit_code=result.returncode, log=str(log))
    # One append write keeps independent lane receipts from interleaving.
    with (root / 'logs' / 'collector-results.log').open('a') as output:
        output.write(json.dumps(row) + '\n')
    print(json.dumps(row), flush=True)
    return result.returncode

def run_lane(root, rows, enabled, lane, lock, execute, clock, is_running):
    try:
        name = 'hero-jobs-company-collector' if lane == 'company' else 'hero-jobs-collector'
        if is_running(name, root):
            return 0, 0
        failed, attempted = 0, 0
        started = clock()
        for _ in range(8 if lane == 'company' else 1):
            if (root / 'state' / 'deploying').exists() or (attempted and clock() - started >= 240):
                break
            selection = schedule.choose(rows, enabled, root / 'state', clock(), lane=lane)
            if not selection[0]:
                break
            attempted += 1
            failed += run_target(root, selection, lane, execute) != 0
        return failed, attempted
    finally:
        lock.close()

def refresh(root, rows, enabled, execute=subprocess.run, clock=time.time, is_running=running):
    if (root / 'state' / 'deploying').exists():
        return 0
    (root / 'logs').mkdir(exist_ok=True)
    jobs = []
    with ThreadPoolExecutor(max_workers=2) as pool:
        for lane, filename in [('general', 'collect.lock'), ('company', 'company-collect.lock')]:
            lock = acquire(root / 'state' / filename)
            if lock is not None:
                jobs.append(pool.submit(run_lane, root, rows, enabled, lane, lock, execute, clock, is_running))
        results = [job.result() for job in jobs]
    if any(attempted for _, attempted in results):
        execute(['docker', 'compose', 'run', '--rm', '-T', '--entrypoint', '/app/recount-companies', 'app'], cwd=root, check=True)
    return 1 if any(failed for failed, _ in results) else 0

def main():
    os.umask(0o077)
    root = Path('/opt/hero-jobs')
    if Path.cwd() != root:
        raise SystemExit('Expected runtime directory /opt/hero-jobs')
    if (root / 'state' / 'deploying').exists():
        return 0
    return refresh(root, schedule.load_rows(), schedule.enabled_providers(root))

if __name__ == '__main__':
    raise SystemExit(main())
