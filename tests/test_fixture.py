from copy import deepcopy
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from uuid import UUID


ROOT = Path(__file__).resolve().parents[1]
FIXTURE = ROOT / "contracts/fixtures/family.json"
CHECK = ROOT / "scripts/check_fixture.py"
MISSING = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"


class FamilyFixtureTests(unittest.TestCase):
    def setUp(self):
        self.data = json.loads(FIXTURE.read_text(encoding="utf-8"))
        self.people = self.data["people"]
        self.events = self.data["events"]

    def run_check(self, *args):
        return subprocess.run(
            [sys.executable, str(CHECK), *args], capture_output=True,
            text=True, timeout=5,
        )

    def assert_rejected(self, field, content=None):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "虚构样例.json"
            if content is None:
                content = json.dumps(self.data)
            path.write_text(content, encoding="utf-8")
            result = self.run_check(path)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(field, result.stderr)
            self.assertNotIn("Traceback", result.stderr)

    def test_default_sample_passes(self):
        result = self.run_check()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIs(self.data["synthetic"], True)
        self.assertEqual(len(self.people), 16)
        self.assertEqual(len({UUID(p["id"]) for p in self.people}), 16)

    def test_two_branches_each_reach_five_generations(self):
        parents = {p["id"]: p["parentIds"] for p in self.people}

        def depth(person):
            return 1 + max((depth(p) for p in parents[person]), default=0)

        self.assertEqual(max(map(depth, parents)), 5)
        self.assertTrue(any(
            [depth(p) for p in pair] == [4, 4] for pair in parents.values()
        ))

    def test_namesakes_in_separate_branches_keep_their_own_events(self):
        people = {p["id"]: p for p in self.people}
        first, second = [people[e["personId"]] for e in self.events]
        self.assertEqual(first["name"], second["name"])
        self.assertNotEqual(first["id"], second["id"])
        self.assertNotEqual(first["parentIds"], second["parentIds"])

    def test_original_date_precision(self):
        self.assertEqual(self.events[0]["date"], {
            "precision": "circa-year", "year": 1990, "original": "约 1990 年",
        })
        self.assertEqual(self.events[1]["date"], {"precision": "unknown"})

    def test_requires_explicit_synthetic_marker(self):
        for value in (False, 1, "true"):
            with self.subTest(value=value):
                self.data["synthetic"] = value
                self.assert_rejected("synthetic")

    def test_duplicate_id(self):
        self.people[1]["id"] = self.people[0]["id"]
        self.assert_rejected("people[1].id")

    def test_repeated_event_id(self):
        self.events[1]["id"] = self.events[0]["id"]
        self.assert_rejected("events[1].id")

    def test_invalid_id(self):
        self.people[0]["id"] = "invalid"
        self.assert_rejected("people[0].id")

    def test_missing_parent(self):
        self.people[0]["parentIds"] = [MISSING]
        self.assert_rejected("people[0].parentIds[0]")

    def test_duplicate_parent(self):
        self.people[0]["parentIds"] = [self.people[1]["id"]] * 2
        self.assert_rejected("people[0].parentIds[1]")

    def test_order_is_independent_of_parent_references(self):
        self.people.reverse()
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "family.json"
            path.write_text(json.dumps(self.data), encoding="utf-8")
            result = self.run_check(path)
            self.assertEqual(result.returncode, 0, result.stderr)

    def test_missing_event_person(self):
        self.events[0]["personId"] = MISSING
        self.assert_rejected("events[0].personId")

    def test_self_reference_and_cycle(self):
        for target in (0, 1):
            with self.subTest(target=target):
                self.people[0]["parentIds"] = [self.people[target]["id"]]
                self.people[1]["parentIds"] = [self.people[0]["id"]]
                self.assert_rejected(".parentIds[0]")

    def test_date_does_not_invent_precision(self):
        cases = [(0, "year", True), (0, "month", 1), (0, "original", " "),
                 (1, "year", 1990), (1, "precision", "day")]
        for index, key, value in cases:
            with self.subTest(index=index, key=key):
                sample = deepcopy(self.data)
                sample["events"][index]["date"][key] = value
                self.assert_rejected(f"events[{index}].date.{key}", json.dumps(sample))

    def test_malformed_input(self):
        self.assert_rejected("JSON", "{")
        self.people[1] = None
        self.assert_rejected("people[1]")
