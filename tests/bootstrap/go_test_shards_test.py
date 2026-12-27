from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
PASSING = [f"TestPass{number}" for number in range(11)]


class GoTestShardsTest(unittest.TestCase):
    def run_shards(self, *names, pattern=".", failing=()):
        with tempfile.TemporaryDirectory() as temporary:
            package = Path(temporary)
            (package / "go.mod").write_text("module example.invalid/fixture\n\ngo 1.27\n", encoding="utf-8")
            bodies = "".join(f"func {name}(t *testing.T) {{ {'t.Fail()' if name in failing else ''} }}\n" for name in names)
            (package / "fixture_test.go").write_text(f'package fixture\n\nimport "testing"\n\n{bodies}', encoding="utf-8")
            (package / "nested").mkdir()
            (package / "nested/nested_test.go").write_text(
                'package nested\n\nimport "testing"\n\nfunc TestPassNested(t *testing.T) {}\n', encoding="utf-8")
            return subprocess.run([sys.executable, str(ROOT / "scripts/go-test-shards.py"), pattern, "1m"], cwd=package,
                                  capture_output=True, text=True, encoding="utf-8")

    def test_every_matching_test_of_every_package_runs_exactly_once(self):
        result = self.run_shards(*PASSING, "TestOther", pattern="^TestPass")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(sorted(re.findall(r"^--- PASS: (\w+)", result.stdout, re.MULTILINE)),
                         sorted([*PASSING, "TestPassNested"]))

    def test_a_failure_in_one_group_fails_the_run_and_keeps_its_output(self):
        for name in (PASSING[0], PASSING[-1]):
            with self.subTest(name=name):
                result = self.run_shards(*PASSING, failing=(name,))
                self.assertEqual(result.returncode, 1)
                self.assertIn(f"--- FAIL: {name}", result.stdout)

    def test_a_pattern_without_a_test_fails(self):
        self.assertNotEqual(self.run_shards(*PASSING, pattern="^TestMissing$").returncode, 0)


if __name__ == "__main__":
    unittest.main()
