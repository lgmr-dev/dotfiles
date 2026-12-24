import importlib.util
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("ci_plan", ROOT / "scripts/ci-plan.py")
ci_plan = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(ci_plan)
PINS = json.loads((ROOT / ci_plan.ARCHIVE_PINS).read_text(encoding="utf-8"))


class CIPlanTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.environment = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        self.environment["HOME"] = str(self.root)
        self.git("init", "-q")
        self.write(ci_plan.CATALOG, (ROOT / ci_plan.CATALOG).read_text(encoding="utf-8"))
        self.write(ci_plan.ARCHIVE_PINS, json.dumps(PINS))
        self.write("installer/state.go", "package installer\n")
        self.commit()

    def git(self, *arguments):
        identity = ("-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false",
                    "-c", "core.hooksPath=/dev/null")
        subprocess.run(["git", "-C", str(self.root), *identity, *arguments], check=True, capture_output=True,
                       env=self.environment)

    def write(self, path, text):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text, encoding="utf-8")

    def commit(self):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "fixture")

    def plan(self):
        self.commit()
        result = subprocess.run([sys.executable, str(ROOT / "scripts/ci-plan.py"), "HEAD^1", "HEAD"], cwd=self.root,
                                check=True, capture_output=True, text=True, env=self.environment)
        return set(json.loads(result.stdout))

    def bump(self, *resources):
        pins = json.loads(json.dumps(PINS))
        for resource in resources:
            next(iter(pins["resources"][resource].values()))["version"] = "9999.0.0"
        self.write(ci_plan.ARCHIVE_PINS, json.dumps(pins))

    def test_documentation_selects_no_native_area(self):
        self.write("docs/guide.md", "text\n")
        self.write("README.md", "text\n")
        self.assertEqual(self.plan(), set())

    def test_an_unknown_path_selects_every_area(self):
        self.write("docs/guide.md", "text\n")
        self.write("new-tool/config", "text\n")
        self.assertEqual(self.plan(), ci_plan.AREAS)

    def test_a_move_into_the_documentation_selects_the_areas_of_the_old_path(self):
        (self.root / "docs").mkdir()
        self.git("mv", "installer/state.go", "docs/state.go")
        self.assertEqual(self.plan(), ci_plan.AREAS)

    def test_a_pin_selects_the_suites_that_install_it(self):
        for resource, areas in (("tool.jq", {"archives", "engine"}), ("tool.zen", {"archives", "desktop", "engine"}),
                                ("tool.claude", {"archives", "engine", "journey"}),
                                ("tool.cmake", {"archives", "engine", "neovim"}),
                                ("tool.gersemi", {"archives", "engine", "neovim", "windows-vendor"})):
            with self.subTest(resource=resource):
                self.bump(resource)
                self.assertEqual(self.plan(), areas)
                self.bump()
                self.commit()

    def test_only_a_pin_bump_of_the_homebrew_installer_skips_other_suites(self):
        path = "installer/homebrew_bootstrap.go"
        source = 'package installer\n\nconst homebrewBootstrapCommit = "' + "a" * 40 + '"\n'
        self.write(path, source)
        self.assertEqual(self.plan(), ci_plan.AREAS)
        self.write(path, source.replace("a" * 40, "b" * 40))
        self.assertEqual(self.plan(), {"brew", "engine", "fresh-homebrew", "missing-clt"})
        self.write(path, source.replace("Commit", "Revision"))
        self.assertEqual(self.plan(), ci_plan.AREAS)

    def test_a_moved_statement_in_the_homebrew_installer_selects_every_area(self):
        path = "installer/homebrew_bootstrap.go"
        lines = ["package installer", "func observe() {", "present = true", "check()", "report()", "}"]
        self.write(path, "\n".join(lines) + "\n")
        self.commit()
        lines.insert(4, lines.pop(2))
        self.write(path, "\n".join(lines) + "\n")
        self.assertEqual(self.plan(), ci_plan.AREAS)

    def test_a_format_change_of_the_pins_selects_every_area(self):
        self.write(ci_plan.ARCHIVE_PINS, json.dumps({**PINS, "schema": 2}))
        self.assertEqual(self.plan(), ci_plan.AREAS)

    def test_the_workflows_and_the_selector_use_the_same_areas(self):
        catalog = {resource["id"] for resource in json.loads((ROOT / ci_plan.CATALOG).read_text(encoding="utf-8"))["resources"]}
        self.assertLessEqual({root for roots in ci_plan.ARCHIVE_ROOTS.values() for root in roots}, catalog)
        used = set()
        for name in ("installer-engine", "test"):
            workflow = (ROOT / f".github/workflows/{name}.yml").read_text(encoding="utf-8")
            used |= set(re.findall(r"contains\(fromJSON\(needs\.plan\.outputs\.areas\), '([^']+)'\)", workflow))
        used |= {area for areas in json.loads((ROOT / ".github/mac-suites.json").read_text(encoding="utf-8")).values() for area in areas}
        self.assertEqual(used, ci_plan.AREAS)


if __name__ == "__main__":
    unittest.main()
