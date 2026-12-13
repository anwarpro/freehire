import datetime as dt
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("disk_maintenance", Path(__file__).with_name("disk-maintenance.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
NOW = dt.datetime(2026, 12, 13, tzinfo=dt.timezone.utc)


def image(identifier, days, *tags):
    return {"Id": identifier, "Created": (NOW - dt.timedelta(days=days)).isoformat(), "RepoTags": list(tags)}


class RetentionSafetyTests(unittest.TestCase):
    def setUp(self):
        self.images = [image("r1", 20, "hero-jobs-web:before-newest"),
                       image("r2", 25, "hero-jobs-web:before-second"),
                       image("old", 40, "hero-jobs-web:before-old")]

    def selected(self, extra=(), used=()):
        return {i["Id"] for i in module.candidates(self.images + list(extra), set(used), NOW)}

    def test_keeps_two_rollback_images_even_when_old(self):
        self.assertEqual(self.selected(), {"old"})

    def test_preserves_stopped_and_running_container_references(self):
        self.assertEqual(self.selected(used=["old"]), set())

    def test_preserves_local_shared_and_unrelated_tags(self):
        for tag in ["hero-jobs-web:local", "another-app:before-release", "hero-jobs-build:local"]:
            with self.subTest(tag=tag):
                self.assertEqual(self.selected([image("shared", 50, "hero-jobs-web:before-ancient", tag)]), {"old"})

    def test_recent_rollback_is_not_deleted(self):
        recent = [image("a", 1, "hero-jobs-app:before-a"), image("b", 2, "hero-jobs-app:before-b"),
                  image("c", 3, "hero-jobs-app:before-c")]
        self.assertEqual(self.selected(recent), {"old"})

    def test_each_service_retains_its_own_two_images(self):
        self.assertEqual(self.selected([image("app", 50, "hero-jobs-app:before-release")]), {"old"})

    def test_untagged_images_are_not_deleted(self):
        self.assertEqual(self.selected([image("untagged", 50)]), {"old"})

    def test_removes_all_old_aliases_only_if_all_are_rollbacks(self):
        self.assertIn("aliases", self.selected([image("aliases", 50, "hero-jobs-web:before-x", "hero-jobs-web:before-y")]))


if __name__ == "__main__":
    unittest.main()
