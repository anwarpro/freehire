import importlib.util
from pathlib import Path
from datetime import datetime, timezone
from types import SimpleNamespace
import fcntl
import tempfile
import unittest
import threading
import time
import json

spec = importlib.util.spec_from_file_location('refresh_collections', Path(__file__).with_name('refresh-collections.py'))
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)
module = runner.schedule
NOW = 1800000000

def iso(value):
    return datetime.fromtimestamp(value, timezone.utc).isoformat()

def company(**changes):
    row = dict(provider='careerpage', board='https://acme.example/careers', region='', surface='company-career', last_success_at=iso(NOW), quiet_streak=0, listing_fingerprint='not-empty', consecutive_failures=0)
    return {**row, **changes}

class AdaptiveScheduleTests(unittest.TestCase):
    def test_active_stable_and_proven_empty_use_24_48_72_hours(self):
        with tempfile.TemporaryDirectory() as tmp:
            for row, hours in [(company(), 24), (company(quiet_streak=2), 48), (company(listing_fingerprint=module.EMPTY_FINGERPRINT), 72)]:
                policy = module.schedule(row, Path(tmp), NOW)
                self.assertEqual(policy['interval_hours'], hours)
                self.assertEqual(policy['due_epoch'], NOW + hours * 3600)
                self.assertFalse(policy['due'])
    def test_zero_changed_rows_does_not_mean_empty_and_changed_inventory_resets_daily(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(module.schedule(company(last_ingested_count=0), Path(tmp), NOW)['interval_hours'], 24)
            self.assertEqual(module.schedule(company(quiet_streak=0, listing_fingerprint='new'), Path(tmp), NOW)['interval_hours'], 24)
    def test_first_collection_is_due_and_failures_retry_without_daily_delay(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            self.assertTrue(module.schedule(company(last_success_at=None, created_at=iso(NOW-60)), state, NOW)['due'])
            row = company(last_run_at=iso(NOW), consecutive_failures=1)
            self.assertEqual(module.schedule(row, state, NOW)['due_epoch'], NOW + 3600)
            row['cooldown_until'] = iso(NOW + 10 * 3600)
            self.assertEqual(module.schedule(row, state, NOW)['waiting_on'], 'failure_backoff')
    def test_existing_quiet_backoff_and_attempt_stamp_are_respected(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            row = company(quiet_until=iso(NOW + 72 * 3600))
            self.assertEqual(module.schedule(row, state, NOW)['waiting_on'], 'quiet_backoff')
            pending = company(last_success_at=None)
            module.touch(module.stamp_path(pending, state), NOW)
            self.assertFalse(module.schedule(pending, state, NOW + 300)['due'])
    def test_status_is_read_only_and_reports_due_lag(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            row = company(last_success_at=iso(NOW - 25*3600))
            report = module.status([row], state, NOW)
            self.assertEqual(report['due_sources'], 1)
            self.assertEqual(report['sources'][0]['overdue_seconds'], 3600)
            self.assertEqual(list(state.iterdir()), [])
    def test_managed_provider_does_not_enter_general_lane(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(module.choose([company(last_success_at=None)], None, Path(tmp), NOW, lane='general'), ('', '', ''))

class LaneIsolationTests(unittest.TestCase):
    def fixture(self):
        return [company(last_success_at=None), dict(provider='greenhouse', board='', region='', surface='curator')]
    def run_with_lock(self, filename):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp); (root / 'state').mkdir()
            held = (root / 'state' / filename).open('a'); fcntl.flock(held, fcntl.LOCK_EX | fcntl.LOCK_NB)
            calls = []
            def execute(args, **kwargs):
                calls.append(args)
                return SimpleNamespace(returncode=0)
            try:
                self.assertEqual(runner.refresh(root, self.fixture(), None, execute, lambda: NOW, lambda *_: False), 0)
            finally:
                held.close()
            return calls
    def test_busy_general_lane_cannot_block_company(self):
        calls = self.run_with_lock('collect.lock')
        ingest = [c for c in calls if '/app/ingest' in c]
        self.assertEqual(len(ingest), 1)
        self.assertIn('--board=https://acme.example/careers', ingest[0])
        self.assertNotIn('--exclude-company-careers', ingest[0])
    def test_busy_company_lane_cannot_block_general(self):
        calls = self.run_with_lock('company-collect.lock')
        ingest = [c for c in calls if '/app/ingest' in c]
        self.assertEqual(len(ingest), 1)
        self.assertIn('--exclude-company-careers', ingest[0])
    def test_deployment_and_orphan_container_do_not_stamp_unattempted_sources(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp); (root / 'state').mkdir(); (root / 'state' / 'deploying').touch()
            def forbidden(*args, **kwargs):
                self.fail('should not execute Docker')
            self.assertEqual(runner.refresh(root, self.fixture(), None, forbidden), 0)
            (root / 'state' / 'deploying').unlink()
            self.assertEqual(runner.refresh(root, self.fixture(), None, forbidden, lambda: NOW, lambda *_: True), 0)
            self.assertFalse((root / 'state' / 'career-pages').exists())
    def test_company_batch_is_bounded_and_keeps_unattempted_sources_due(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp); (root / 'state').mkdir()
            rows = [company(last_success_at=None, board=f'https://c{i}.example/careers') for i in range(20)]
            calls = []
            def execute(args, **kwargs):
                calls.append(args); return SimpleNamespace(returncode=0)
            self.assertEqual(runner.refresh(root, rows, None, execute, lambda: NOW, lambda *_: False), 0)
            self.assertEqual(len([c for c in calls if '/app/ingest' in c]), 8)
            self.assertEqual(module.status(rows, root / 'state', NOW)['due_sources'], 12)

class WorkerBudgetTests(unittest.TestCase):
    def test_both_lanes_run_but_never_exceed_one_worker_per_lane(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp); (root / 'state').mkdir()
            rows = [company(last_success_at=None, board=f'https://c{i}.example/careers') for i in range(3)]
            rows += [dict(provider='greenhouse', board='', region='', surface='curator')]
            mutex = threading.Lock(); barrier = threading.Barrier(2); active = {}; peak = [0]; first = set()
            def execute(args, **kwargs):
                if '/app/ingest' in args:
                    lane = 'company' if any(a.startswith('--board=') for a in args) else 'general'
                    with mutex:
                        active[lane] = active.get(lane, 0) + 1
                        self.assertEqual(active[lane], 1)
                        peak[0] = max(peak[0], sum(active.values()))
                        wait = lane not in first; first.add(lane)
                    if wait:
                        barrier.wait(timeout=3)
                    time.sleep(0.01)
                    with mutex:
                        active[lane] -= 1
                return SimpleNamespace(returncode=0)
            self.assertEqual(runner.refresh(root, rows, None, execute, lambda: NOW, lambda *_: False), 0)
            self.assertEqual(peak[0], 2)
    def test_lane_budget_leaves_unstarted_sources_unstamped_and_failures_visible(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp); (root / 'state').mkdir()
            rows = [company(last_success_at=None, board=f'https://c{i}.example/careers') for i in range(3)]
            clock = [NOW]
            def execute(args, **kwargs):
                if '/app/ingest' in args:
                    clock[0] += 300
                    return SimpleNamespace(returncode=7)
                return SimpleNamespace(returncode=0)
            self.assertEqual(runner.refresh(root, rows, None, execute, lambda: clock[0], lambda *_: False), 1)
            self.assertEqual(len(list((root / 'state' / 'career-pages').iterdir())), 1)
            receipts = [json.loads(l) for l in (root / 'logs' / 'collector-results.log').read_text().splitlines()]
            self.assertEqual(receipts[0]['exit_code'], 7)

if __name__ == '__main__':
    unittest.main()
