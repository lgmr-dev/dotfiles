from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
PASSING = [f"TestPass{number}" for number in range(11)]


class GoTestShardsTest(unittest.TestCase):
    def run_shards(self, *names, pattern=".", failing=None):
        with tempfile.TemporaryDirectory() as temporary:
            package = Path(temporary)
            (package / "go.mod").write_text("module example.invalid/fixture\n\ngo 1.27\n", encoding="utf-8")
            bodies = "".join(f"func {name}(t *testing.T) {{ {failing if name == PASSING[0] and failing else ''} }}\n" for name in names)
            (package / "fixture_test.go").write_text(f'package fixture\n\nimport (\n"os"\n"testing"\n)\n\nvar _ = os.Exit\n\n{bodies}', encoding="utf-8")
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
        for failing in ("t.Fail()", "os.Exit(0)"):
            with self.subTest(failing=failing):
                result = self.run_shards(*PASSING, failing=failing)
                self.assertEqual(result.returncode, 1)
                self.assertIn(f"--- FAIL: {PASSING[0]}", result.stdout)

    def test_a_pattern_without_a_test_fails(self):
        self.assertNotEqual(self.run_shards(*PASSING, pattern="^TestMissing$").returncode, 0)


if __name__ == "__main__":
    unittest.main()
