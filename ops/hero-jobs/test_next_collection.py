import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('next_collection', Path(__file__).with_name('next-collection.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)

class CollectionRotationTests(unittest.TestCase):
    def test_company_priority_is_bounded_and_preserves_board_scope(self):
        rows = [dict(provider='careerpage', board='https://company.test/jobs?x=1', region='', surface='company-career'),
                dict(provider='greenhouse', board='general', region='', surface='curator')]
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            self.assertEqual(module.choose(rows, {'greenhouse'}, state, 10000000000), ('careerpage', 'https://company.test/jobs?x=1', ''))
            self.assertEqual(module.choose(rows, {'greenhouse'}, state, 0), ('greenhouse', '', ''))
    def test_facebook_joins_provider_rotation_and_respects_enabled_policy(self):
        rows = [dict(provider='facebook', board='', region='', surface='curator')]
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            self.assertEqual(module.choose(rows, {'facebook'}, state, 0), ('facebook', '', ''))
            self.assertEqual(module.choose(rows, set(), state, 0), ('', '', ''))

    def test_invalid_provider_and_control_characters_do_not_become_arguments(self):
        rows = [dict(provider='bad;command', board='x', region='', surface='company-career'),
                dict(provider='careerpage', board='bad\nboard', region='', surface='company-career')]
        with tempfile.TemporaryDirectory() as directory:
            self.assertEqual(module.choose(rows, set(), Path(directory), 0), ('', '', ''))

class ExpandedCompanyRotationTests(unittest.TestCase):
    def test_twenty_six_due_companies_cannot_starve_general_or_social(self):
        rows = [dict(provider='careerpage', board=f'https://company-{i}.test/jobs', region='', surface='company-career') for i in range(26)]
        rows += [dict(provider=p, board='', region='', surface='curator') for p in ('greenhouse', 'facebook')]
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            seen_companies = set()
            seen_providers = set()
            streak = 0
            for i in range(90):
                provider, board, region = module.choose(rows, {'greenhouse', 'facebook'}, state, 100000 + i * 300)
                if board:
                    streak += 1
                    seen_companies.add(board)
                    self.assertEqual(provider, 'careerpage')
                    self.assertLessEqual(streak, 2)
                else:
                    streak = 0
                    seen_providers.add(provider)
            self.assertEqual(len(seen_companies), 26)
            self.assertEqual(seen_providers, {'greenhouse', 'facebook'})

    def test_lane_streak_survives_new_process_and_recovers_invalid_state(self):
        rows = [dict(provider='careerpage', board=f'https://company-{i}.test/jobs', region='', surface='company-career') for i in range(4)]
        rows += [dict(provider='greenhouse', board='', region='', surface='curator')]
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            (state / 'company-streak').write_text('invalid')
            self.assertTrue(module.choose(rows, {'greenhouse'}, state, 100000)[1])
            self.assertTrue(module.choose(rows, {'greenhouse'}, state, 100300)[1])
            self.assertEqual((state / 'company-streak').read_text(), '2\n')
            self.assertEqual(module.choose(rows, {'greenhouse'}, state, 100600), ('greenhouse', '', ''))

    def test_empty_lane_does_not_waste_slots_and_company_interval_is_preserved(self):
        rows = [dict(provider='careerpage', board='https://company.test/jobs', region='', surface='company-career')]
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            self.assertTrue(module.choose(rows, set(), state, 100000)[1])
            self.assertEqual(module.choose(rows, set(), state, 100300), ('', '', ''))
            self.assertTrue(module.choose(rows, set(), state, 103600)[1])

if __name__ == '__main__': unittest.main()
