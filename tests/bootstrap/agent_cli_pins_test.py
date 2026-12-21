"""Offline tests for scripts/update-agent-cli-pins.py (no network)."""

import copy
import datetime
import gzip
import hashlib
import http.client
import importlib.util
import io
import json
import pathlib
import subprocess
import sys
import tarfile
import tempfile
import unittest
import urllib.parse
import zipfile
from unittest import mock

sys.dont_write_bytecode = True
ROOT = pathlib.Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("update_agent_cli_pins", ROOT / "scripts" / "update-agent-cli-pins.py")
pins_script = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(pins_script)
NOW = datetime.datetime(2026, 11, 12, 6, 0, tzinfo=datetime.timezone.utc)


def tgz(files):
    buffer = io.BytesIO()
    with tarfile.open(fileobj=buffer, mode="w:gz") as archive:
        for name, data in files.items():
            info = tarfile.TarInfo(name)
            info.size, info.mode = len(data), 0o755
            archive.addfile(info, io.BytesIO(data))
    return buffer.getvalue()


def zipped(files):
    buffer = io.BytesIO()
    with zipfile.ZipFile(buffer, "w") as archive:
        for name, data in files.items():
            archive.writestr(name, data)
    return buffer.getvalue()


def layout(pin):
    return set(pin.get("commands", {}).values()) | set(pin.get("required_files", [])) | set(pin.get("excluded_files", []))


class FakeNetwork:
    def __init__(self):
        self.texts, self.files = {}, {}

    def text(self, url):
        return self.texts[url]

    def json(self, url):
        return json.loads(self.texts[url])

    def download(self, url, destination):
        data = self.files[url]
        if isinstance(data, Exception):
            raise data
        destination.write_bytes(data)
        return {"sha256": hashlib.sha256(data).hexdigest(), "size": len(data)}


class AgentCLIPinBumpTest(unittest.TestCase):
    versions = {"tool.kiro": "3.999.0", "tool.muse": "1.999.0-R99999.1"}

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.pins_path = pathlib.Path(self.temporary.name) / "archive-pins.json"
        self.original = (ROOT / "installer" / "archive-pins.json").read_text(encoding="utf-8")
        self.pins_path.write_text(self.original, encoding="utf-8")
        self.pins = json.loads(self.original)["resources"]
        self.network = FakeNetwork()
        self.publish_kiro()
        self.publish_muse()

    def publish_kiro(self):
        version = self.versions["tool.kiro"]
        packages = []
        for target, name in pins_script.KIRO_FILES.items():
            pin = self.pins["tool.kiro"][target]
            files = {"kirocli/" + entry: b"kiro" for entry in layout(pin)}
            data = zipped(files) if pin["format"] == "zip" else tgz(files)
            self.network.files[pins_script.KIRO_BASE + urllib.parse.quote(f"{version}/{name}")] = data
            packages.append({"download": f"{version}/{name}", "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)})
        self.network.texts[pins_script.KIRO_BASE + "latest/manifest.json"] = json.dumps({"version": version, "packages": packages}).encode()

    def publish_muse(self):
        version = self.versions["tool.muse"]
        artifacts = {}
        for platform, name in pins_script.MUSE_FILES.values():
            data = f"{name} {version}".encode()
            url = pins_script.MUSE_BASE.format(version=version, file=name)
            self.network.files[url] = data
            artifacts[platform] = {"url": url, "checksum": hashlib.sha256(data).hexdigest(), "size": len(data)}
        manifest = pins_script.MUSE_BASE.format(version=version, file="manifest.json")
        self.network.texts[manifest] = json.dumps({"version": version, "checksum_algorithm": "sha256", "artifacts": artifacts}).encode()
        self.network.texts[pins_script.MUSE_CHANNEL] = json.dumps({"channel": "muse-stable", "version": version, "manifest_url": manifest, "state": "public"}).encode()

    def run_bump(self, tools=None, expected_status=0):
        summary = pathlib.Path(self.temporary.name) / "summary.md"
        failures = pathlib.Path(self.temporary.name) / "failures.txt"
        argv = ["--pins", str(self.pins_path), "--summary", str(summary), "--failures", str(failures)]
        argv += ["--tools", tools or ",".join(self.versions)]
        with mock.patch("builtins.print"):
            self.assertEqual(pins_script.main(argv, network=self.network, now=NOW), expected_status)
        return json.loads(self.pins_path.read_text(encoding="utf-8"))["resources"], summary.read_text(encoding="utf-8"), failures.read_text(encoding="utf-8")

    def test_bumps_every_tool_after_its_vendor_verification(self):
        resources, summary, failures = self.run_bump()
        self.assertEqual(failures, "")
        for tool, version in self.versions.items():
            for target, pin in resources[tool].items():
                before = self.pins[tool][target]
                self.assertEqual(pin["version"], version, (tool, target))
                self.assertIn(version, urllib.parse.unquote(pin["url"]))
                data = self.network.files[pin["url"]]
                self.assertEqual(pin["sha256"], hashlib.sha256(data).hexdigest())
                unchanged = {key: value for key, value in pin.items() if key not in ("version", "url", "sha256")}
                self.assertEqual(unchanged, {key: value for key, value in before.items() if key not in ("version", "url", "sha256")})
            self.assertIn(f"`{tool}`:", summary)
        self.assertEqual(resources["tool.kiro"]["darwin/arm64"]["url"], pins_script.KIRO_BASE + self.versions["tool.kiro"] + "/kirocli-universal-darwin.tar.gz")

    def test_current_versions_leave_the_pins_byte_identical(self):
        self.versions = {tool: sorted({pin["version"] for pin in self.pins[tool].values()})[0] for tool in self.versions}
        self.network = FakeNetwork()
        self.publish_kiro()
        self.publish_muse()
        _, summary, failures = self.run_bump()
        self.assertEqual(failures, "")
        self.assertEqual(self.pins_path.read_text(encoding="utf-8"), self.original)
        self.assertEqual(summary.count("is current"), 2)

    def assertOnlyToolFailed(self, tool, message):
        resources, _, failures = self.run_bump(expected_status=1)
        self.assertIn(f"`{tool}`", failures)
        self.assertIn(message, failures)
        self.assertEqual(resources[tool], self.pins[tool])
        for other in set(self.versions) - {tool}:
            self.assertEqual({pin["version"] for pin in resources[other].values()}, {self.versions[other]})

    def test_kiro_files_must_match_their_release_manifest(self):
        url = pins_script.KIRO_BASE + self.versions["tool.kiro"] + "/kirocli-aarch64-linux.zip"
        self.network.files[url] = self.network.files[url] + b"\0"
        self.assertOnlyToolFailed("tool.kiro", "does not match its release manifest")

    def test_muse_files_must_match_their_release_manifest(self):
        url = pins_script.MUSE_BASE.format(version=self.versions["tool.muse"], file="muse-x86-linux")
        self.network.files[url] += b"tampered"
        self.assertOnlyToolFailed("tool.muse", "does not match its release manifest")

    def test_prereleases_are_never_pinned(self):
        self.versions = {**self.versions, "tool.kiro": "3.1000.0-beta.1"}
        self.publish_kiro()
        self.assertOnlyToolFailed("tool.kiro", "not a plain release version")

    def test_major_release_is_reported_without_changing_pins(self):
        self.versions = {**self.versions, "tool.kiro": "4.0.0"}
        self.publish_kiro()
        resources, summary, failures = self.run_bump("tool.kiro")
        self.assertEqual(resources["tool.kiro"], self.pins["tool.kiro"])
        self.assertEqual(failures, "")
        self.assertIn("4.0.0 held", summary)


class GitHubPinBumpTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.path = pathlib.Path(self.temporary.name) / "archive-pins.json"
        self.original = (ROOT / "installer/archive-pins.json").read_text()
        self.path.write_text(self.original)
        self.pins = json.loads(self.original)["resources"]
        self.policy = json.loads((ROOT / "scripts/archive-pin-updates.json").read_text())
        self.network = FakeNetwork()
        self.releases = []

    def publish(self, tool, version, age=datetime.timedelta(days=30)):
        recipe = self.policy["github"][tool]
        assets = []
        for target, pin in self.pins[tool].items():
            name = recipe["assets"][target].format(version=version)
            url = f"https://github.com/{recipe['repository']}/releases/download/{recipe['tag'].format(version=version)}/{name}"
            prefix = "root/" * pin.get("strip_components", 0)
            files = {prefix + entry: b"binary" for entry in layout(pin)}
            if pin["format"] == "file":
                data = b"binary"
            elif pin["format"] == "gzip":
                data = gzip.compress(b"binary")
            elif pin["format"] == "zip":
                data = zipped(files)
            else:
                data = tgz(files)
            self.network.files[url] = data
            assets.append({"name": name, "browser_download_url": url, "digest": "sha256:" + hashlib.sha256(data).hexdigest()})
        self.release = {"tag_name": recipe['tag'].format(version=version), "draft": False, "prerelease": False,
                        "published_at": (NOW - age).isoformat().replace("+00:00", "Z"), "assets": assets}
        self.releases.insert(0, self.release)
        self.api = f"https://api.github.com/repos/{recipe['repository']}/releases?per_page=100"
        self.sync()

    def sync(self):
        self.network.texts[self.api] = json.dumps(self.releases).encode()
        self.network.texts[self.api.replace("releases?per_page=100", "releases/latest")] = json.dumps(self.releases[0]).encode()

    def run_bump(self, tool, expected=0):
        summary = self.path.with_suffix(".md")
        with mock.patch("builtins.print"):
            result = pins_script.main(["--pins", str(self.path), "--tools", tool, "--summary", str(summary)], network=self.network, now=NOW)
        self.assertEqual(result, expected)
        return json.loads(self.path.read_text())["resources"], summary.read_text()

    def test_github_archives_and_single_files_update_all_targets(self):
        for tool, version in [("tool.fzf", "0.99.0"), ("tool.t3", "0.99.0"), ("tool.jq", "1.99.0"), ("tool.taplo", "0.99.0")]:
            with self.subTest(tool=tool):
                self.publish(tool, version)
                resources, _ = self.run_bump(tool)
                for target, pin in resources[tool].items():
                    self.assertEqual(pin["version"], version)
                    self.assertEqual(pin["sha256"], hashlib.sha256(self.network.files[pin["url"]]).hexdigest())
                    self.assertEqual({k: v for k, v in pin.items() if k not in ("version", "url", "sha256")},
                                     {k: v for k, v in self.pins[tool][target].items() if k not in ("version", "url", "sha256")})

    def test_invalid_github_releases_leave_every_target_unchanged(self):
        for fault in ("missing digest", "bad digest", "missing asset", "layout", "prerelease"):
            with self.subTest(fault=fault):
                self.path.write_text(self.original)
                self.releases.clear()
                self.publish("tool.fzf", "0.99.0")
                asset = self.release["assets"][-1]
                if fault == "missing digest":
                    asset.pop("digest")
                elif fault == "bad digest":
                    asset["digest"] = "sha256:" + "0" * 64
                elif fault == "missing asset":
                    self.release["assets"].pop()
                elif fault == "layout":
                    data = tgz({"unexpected": b"x"})
                    self.network.files[asset["browser_download_url"]] = data
                    asset["digest"] = "sha256:" + hashlib.sha256(data).hexdigest()
                elif fault == "prerelease":
                    self.release["prerelease"] = True
                self.sync()
                resources, _ = self.run_bump("tool.fzf", expected=1)
                self.assertEqual(resources, self.pins)

    def test_major_github_release_is_held_before_download(self):
        self.publish("tool.fzf", "1.0.0")
        self.network.files.clear()
        resources, summary = self.run_bump("tool.fzf")
        self.assertEqual(resources, self.pins)
        self.assertIn("1.0.0 held", summary)

    def test_ignored_tag_is_never_proposed(self):
        self.publish("tool.xremap", "0.16.6")
        self.publish("tool.xremap", "0.15.99")
        self.publish("tool.xremap", "0.15.10")
        resources, _ = self.run_bump("tool.xremap")
        self.assertEqual({pin["version"] for pin in resources["tool.xremap"].values()}, {"0.15.99"})

    def test_release_below_the_pin_is_never_a_downgrade(self):
        self.publish("tool.fzf", "0.1.0")
        resources, summary = self.run_bump("tool.fzf")
        self.assertEqual(resources, self.pins)
        self.assertIn("no release in the pinned major version is newer than the pin", summary)

    def test_older_release_with_a_higher_number_does_not_replace_latest(self):
        self.publish("tool.fzf", "0.99.0")
        self.publish("tool.fzf", "0.98.0")
        resources, _ = self.run_bump("tool.fzf")
        self.assertEqual({pin["version"] for pin in resources["tool.fzf"].values()}, {"0.98.0"})

    def test_maintenance_release_below_the_pin_does_not_hide_a_newer_release(self):
        self.publish("tool.fzf", "0.99.0")
        self.publish("tool.fzf", "0.74.1")
        resources, _ = self.run_bump("tool.fzf")
        self.assertEqual({pin["version"] for pin in resources["tool.fzf"].values()}, {"0.99.0"})

    def test_held_major_still_lets_the_pinned_major_update(self):
        self.publish("tool.fzf", "0.99.0")
        self.publish("tool.fzf", "1.0.0")
        resources, summary = self.run_bump("tool.fzf")
        self.assertEqual({pin["version"] for pin in resources["tool.fzf"].values()}, {"0.99.0"})
        self.assertIn("1.0.0 held", summary)

    def test_github_release_waits_until_it_is_three_days_old(self):
        for age, expected in [(datetime.timedelta(days=3) - datetime.timedelta(seconds=1), None), (datetime.timedelta(days=3), "0.99.0")]:
            with self.subTest(age=age):
                self.path.write_text(self.original)
                self.releases.clear()
                self.publish("tool.fzf", "0.99.0", age=age)
                resources, summary = self.run_bump("tool.fzf")
                if expected:
                    self.assertEqual({pin["version"] for pin in resources["tool.fzf"].values()}, {expected})
                else:
                    self.assertEqual(resources, self.pins)
                    self.assertIn("0.99.0 is not three days old yet", summary)

    def test_young_latest_release_falls_back_to_the_newest_old_enough_release(self):
        self.publish("tool.fzf", "0.98.0")
        self.publish("tool.fzf", "0.99.0", age=datetime.timedelta(hours=1))
        resources, _ = self.run_bump("tool.fzf")
        self.assertEqual({pin["version"] for pin in resources["tool.fzf"].values()}, {"0.98.0"})

    def test_github_release_without_a_publication_date_is_never_pinned(self):
        for published in (None, "not a date"):
            with self.subTest(published=published):
                self.path.write_text(self.original)
                self.releases.clear()
                self.publish("tool.fzf", "0.99.0")
                self.release["published_at"] = published
                self.sync()
                resources, _ = self.run_bump("tool.fzf")
                self.assertEqual(resources, self.pins)

    def test_github_assets_respect_the_installer_download_limit(self):
        for size, status in [(538_725_004, 0), (1_073_741_824, 0), (1_073_741_825, 1)]:
            with self.subTest(size=size):
                self.path.write_text(self.original)
                self.releases.clear()
                self.publish("tool.t3", "0.99.0")
                self.release["assets"][-1]["size"] = size
                self.sync()
                resources, summary = self.run_bump("tool.t3", expected=status)
                if status:
                    self.assertEqual(resources, self.pins)
                    self.assertIn("size limit", summary)
                else:
                    self.assertEqual({pin["version"] for pin in resources["tool.t3"].values()}, {"0.99.0"})

    def test_one_malformed_reply_fails_only_its_tool(self):
        for fault in ("list reply", "null size", "truncated download"):
            with self.subTest(fault=fault):
                self.path.write_text(self.original)
                self.releases = []
                self.publish("tool.fd", "10.99.0")
                self.releases = []
                self.publish("tool.fzf", "0.99.0")
                if fault == "list reply":
                    self.network.texts[self.api.replace("releases?per_page=100", "releases/latest")] = json.dumps(self.releases).encode()
                elif fault == "null size":
                    self.release["assets"][-1]["size"] = None
                    self.sync()
                else:
                    self.network.files[self.release["assets"][-1]["browser_download_url"]] = http.client.IncompleteRead(b"")
                resources, summary = self.run_bump("tool.fd,tool.fzf", expected=1)
                self.assertEqual({pin["version"] for pin in resources["tool.fd"].values()}, {"10.99.0"})
                self.assertEqual(resources["tool.fzf"], self.pins["tool.fzf"])
                self.assertIn("Failed verification:\n- `tool.fzf`", summary)

    def test_superfile_accepts_the_publishers_dot_slash_archive_prefix(self):
        self.publish("tool.superfile", "1.99.0")
        asset = next(asset for asset in self.release["assets"] if asset["name"] == "superfile-linux-v1.99.0-amd64.tar.gz")
        data = tgz({"./dist/superfile-linux-v1.99.0-amd64/spf": b"binary"})
        self.network.files[asset["browser_download_url"]] = data
        asset["digest"] = "sha256:" + hashlib.sha256(data).hexdigest()
        self.sync()
        resources, _ = self.run_bump("tool.superfile")
        self.assertEqual({pin["version"] for pin in resources["tool.superfile"].values()}, {"1.99.0"})

    def test_gersemi_cannot_update_without_the_mason_snapshot(self):
        url = "https://github.com/BlankSpruce/gersemi/releases/download/0.29.3/gersemi-windows.exe"
        data = b"binary"
        self.network.files[url] = data
        self.network.texts["https://api.github.com/repos/BlankSpruce/gersemi/releases/latest"] = json.dumps({
            "tag_name": "0.29.3", "assets": [{"name": "gersemi-windows.exe", "browser_download_url": url,
                                             "digest": "sha256:" + hashlib.sha256(data).hexdigest()}]
        }).encode()
        with mock.patch("sys.stderr", new=io.StringIO()), mock.patch("builtins.print"), self.assertRaises(SystemExit) as rejected:
            pins_script.main(["--pins", str(self.path), "--tools", "tool.gersemi"], network=self.network)
        self.assertEqual(rejected.exception.code, 2)
        self.assertEqual(self.path.read_text(), self.original)

    def test_retired_agent_pins_never_update(self):
        for tool in ("tool.claude", "tool.codex", "tool.copilot", "tool.opencode", "tool.pi"):
            with self.subTest(tool=tool):
                with mock.patch("sys.stderr", new=io.StringIO()), mock.patch("builtins.print"), self.assertRaises(SystemExit) as rejected:
                    pins_script.main(["--pins", str(self.path), "--tools", tool], network=self.network, now=NOW)
                self.assertEqual(rejected.exception.code, 2)
                self.assertEqual(self.path.read_text(), self.original)

    def test_coverage_rejects_an_unlisted_resource_and_an_unlisted_target(self):
        for change in ("resource", "target"):
            with self.subTest(change=change):
                document = json.loads(self.original)
                if change == "resource":
                    document["resources"]["tool.new"] = copy.deepcopy(self.pins["tool.fzf"])
                else:
                    document["resources"]["tool.fzf"]["linux/new"] = copy.deepcopy(self.pins["tool.fzf"]["linux/amd64"])
                self.path.write_text(json.dumps(document))
                result = subprocess.run([sys.executable, str(ROOT / "scripts/update-agent-cli-pins.py"),
                                         "--pins", str(self.path), "--check-coverage"], capture_output=True, text=True)
                self.assertEqual(result.returncode, 1)
                self.assertIn("Pin coverage failed", result.stderr)


if __name__ == "__main__":
    unittest.main()
