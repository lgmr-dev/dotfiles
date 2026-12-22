#!/usr/bin/env python3
"""Print the CI areas that the change between two commits can affect.

A path that no rule matches selects every area.
"""

from __future__ import annotations

import json
import re
import subprocess
import sys
from typing import Any

CATALOG = "installer/resources.json"
ARCHIVE_PINS = "installer/archive-pins.json"
HOMEBREW_PINS = ("installer/homebrew_bootstrap.go", "installer/homebrew_bootstrap_test.go")

AREAS = frozenset({
    "agents", "apt", "archives", "bootstrap", "brew", "desktop", "engine", "fresh-homebrew", "journey", "languages",
    "missing-clt", "neovim", "quality", "race", "sentinel", "windows", "windows-vendor",
})

RULES: tuple[tuple[str, frozenset[str]], ...] = tuple((pattern, frozenset(areas)) for pattern, areas in (
    (r"docs/.+|[^/]+\.md|installer/README\.md|LICENSE|LICENSES/.+", ()),
    (r"\.github/(rulesets/.+|check-identities\.json|settings\.yml|CODEOWNERS|pull_request_template\.md)", ()),
    (r"\.github/workflows/(agent-cli-pins|release)\.yml", ()),
    (r"renovate\.json|scripts/validate-renovate(\.sh|-inventory\.py)", ()),
    (r"\.github/workflows/test\.yml|release/.+", ("quality",)),
    (r"\.github/workflows/installer-engine\.yml", AREAS - {"quality"}),
    (r"tests/nvim/.+", ("neovim", "quality")),
    (r"tests/(aerospace|bootstrap|ghostty|powershell|shell|starship|static|tmux|xcompose)/.+", ("quality",)),
    (r"nvim/.+", ("engine", "neovim", "quality")),
    (r"installer/linux-code-pins\.json", ("desktop", "engine")),
    (r"installer/linux-package-pins\.json", ("apt", "engine")),
    (r"installer/windows-app-pins\.json", ("engine", "windows")),
    (r"installer/bootstrap-toolchain\.tsv", ("bootstrap", "engine", "journey", "quality")),
))

ARCHIVE_ROOTS = {
    "agents": ("t3-code", "claude-code", "codex", "kiro-cli", "copilot-cli", "muse-code", "opencode", "pi"),
    "apt": ("gh-dash", "tailscale", "tmux", "zsh"),
    "bootstrap": ("ripgrep",),
    "brew": ("gh-dash", "tmux"),
    "desktop": ("aerospace", "font.hack", "ghostty", "mac-keyboard", "obsidian", "openwhispr", "t3-code-app", "vscode",
                "windows-terminal", "zen"),
    "journey": ("claude-code", "ripgrep", "tool.claude"),
    "languages": ("tool.latex2text", "tool.node", "tool.python", "tool.rust", "tool.yamllint"),
    "neovim": ("codex", "neovim"),
    "quality": ("tool.nvim", "tool.starship", "tool.tree-sitter"),
    "sentinel": ("sentinel",),
    "windows": ("tool.git", "tool.make"),
    "windows-vendor": ("tool.clang-format", "tool.gersemi", "tool.latex2text", "tool.python", "tool.yamllint"),
}


def closure(resources: list[dict[str, Any]], roots: tuple[str, ...]) -> set[str]:
    catalog = {resource["id"]: resource for resource in resources}
    found: set[str] = set()
    pending = list(roots)
    while pending:
        identity = pending.pop()
        if identity in found:
            continue
        found.add(identity)
        resource = catalog.get(identity, {})
        pending += resource.get("requires", [])
        for required in resource.get("platform_requires", {}).values():
            pending += required
    return found


def archive_areas(before: dict[str, Any], after: dict[str, Any], resources: list[dict[str, Any]]) -> frozenset[str]:
    if {key: value for key, value in before.items() if key != "resources"} != {
            key: value for key, value in after.items() if key != "resources"}:
        return AREAS
    old, new = before["resources"], after["resources"]
    changed = {identity for identity in old.keys() | new.keys() if old.get(identity) != new.get(identity)}
    return frozenset({"archives", "engine"} | {
        area for area, roots in ARCHIVE_ROOTS.items() if changed & closure(resources, roots)})


def homebrew_areas(diff: str) -> frozenset[str]:
    without_pins = re.sub(r'"[0-9a-f]{40}(?:[0-9a-f]{24})?"', '""', diff)
    hunks = re.split(r"^@@ .*$", without_pins, flags=re.MULTILINE)[1:]
    if not hunks or any(re.findall("^-(.*)$", hunk, re.MULTILINE) != re.findall(r"^\+(.*)$", hunk, re.MULTILINE)
                        for hunk in hunks):
        return AREAS
    return frozenset({"brew", "engine", "fresh-homebrew", "missing-clt"})


def path_areas(path: str) -> frozenset[str]:
    return next((areas for pattern, areas in RULES if re.fullmatch(pattern, path)), AREAS)


def git(*arguments: str) -> str:
    return subprocess.run(["git", *arguments], check=True, capture_output=True, text=True, encoding="utf-8").stdout


def changed_areas(base: str, head: str) -> frozenset[str]:
    selected: frozenset[str] = frozenset()
    for path in git("diff", "--name-only", "--no-renames", "-z", base, head).split("\0")[:-1]:
        if path == ARCHIVE_PINS:
            before, after, catalog = (json.loads(git("show", f"{commit}:{name}")) for commit, name in (
                (base, ARCHIVE_PINS), (head, ARCHIVE_PINS), (head, CATALOG)))
            selected |= archive_areas(before, after, catalog["resources"])
        elif path in HOMEBREW_PINS:
            selected |= homebrew_areas(git("diff", "--unified=0", base, head, "--", path))
        else:
            selected |= path_areas(path)
    return selected


def main() -> None:
    if sys.argv[1:] == ["--all"]:
        selected = AREAS
    elif len(sys.argv) == 3:
        selected = changed_areas(sys.argv[1], sys.argv[2])
    else:
        sys.exit("usage: ci-plan.py --all | ci-plan.py <base> <head>")
    print(json.dumps(sorted(selected)))


if __name__ == "__main__":
    main()
