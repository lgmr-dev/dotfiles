#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
cd "$REPO_ROOT"

python3 - <<'PY'
import json
import pathlib
import re
import subprocess
import sys

root = pathlib.Path(".")
failures = []


def fail(message):
    failures.append(message)


def load_json(path):
    with open(path, encoding="utf-8") as fh:
        return json.load(fh)


def rule_types(ruleset):
    return {rule["type"] for rule in ruleset["rules"]}


def pull_request_rule(ruleset):
    for rule in ruleset["rules"]:
        if rule["type"] == "pull_request":
            return rule["parameters"]
    fail(f"{ruleset['name']} is missing a pull_request rule")
    return {}


def external_action_ref(line):
    match = re.search(r"\buses:\s*([^@\s]+)@([^\s#]+)", line)
    if not match or match.group(1).startswith("./"):
        return None
    return match.group(1), match.group(2)


for probe, should_fail in (
    ("uses: actions/checkout@v4", True),
    ("uses: owner/action@0123456789abcdef0123456789abcdef01234567 # v1", False),
    ("uses: ./local-action", False),
):
    parsed = external_action_ref(probe)
    invalid = bool(parsed and not re.fullmatch(r"[0-9a-f]{40}", parsed[1]))
    if invalid != should_fail:
        fail(f"external Actions SHA scanner self-test failed for: {probe}")


integrity = load_json(".github/rulesets/main-integrity.json")
review = load_json(".github/rulesets/main-review.json")
owner_updates = load_json(".github/rulesets/main-owner-updates.json")

for ruleset in (integrity, review, owner_updates):
    if ruleset.get("target") != "branch":
        fail(f"{ruleset['name']} must target branches")
    if ruleset.get("enforcement") != "active":
        fail(f"{ruleset['name']} must be active")
    refs = ruleset.get("conditions", {}).get("ref_name", {}).get("include", [])
    if refs != ["refs/heads/main"]:
        fail(f"{ruleset['name']} must target only refs/heads/main")

if integrity.get("bypass_actors") != []:
    fail("integrity ruleset must have no bypass actors")

review_bypass = review.get("bypass_actors", [])
expected_bypass = [
    {"actor_id": None, "actor_type": "OrganizationAdmin", "bypass_mode": "pull_request"}
]
if review_bypass != expected_bypass:
    fail("review ruleset must have only the owner pull_request bypass")
if owner_updates.get("bypass_actors", []) != expected_bypass:
    fail("owner-updates ruleset must have only the owner pull_request bypass")

integrity_rules = rule_types(integrity)
for required in ("pull_request", "required_status_checks", "code_scanning", "required_linear_history", "deletion", "non_fast_forward"):
    if required not in integrity_rules:
        fail(f"integrity ruleset is missing {required}")
if "required_status_checks" in rule_types(review):
    fail("review ruleset must not contain required_status_checks")
if rule_types(owner_updates) != {"update"}:
    fail("owner-updates ruleset must contain only the update rule")

code_scanning_rules = [rule for rule in integrity["rules"] if rule["type"] == "code_scanning"]
expected_code_scanning_tools = [
    {
        "tool": "CodeQL",
        "alerts_threshold": "errors",
        "security_alerts_threshold": "high_or_higher",
    }
]
if len(code_scanning_rules) != 1:
    fail("integrity ruleset must contain exactly one code_scanning rule")
elif code_scanning_rules[0].get("parameters", {}).get("code_scanning_tools") != expected_code_scanning_tools:
    fail("integrity CodeQL rule must block errors and high-or-higher security alerts")

integrity_pr = pull_request_rule(integrity)
review_pr = pull_request_rule(review)
if integrity_pr.get("required_approving_review_count") != 0:
    fail("integrity ruleset must require PRs without review approvals")
if integrity_pr.get("allowed_merge_methods") != ["squash"]:
    fail("integrity ruleset must enforce squash-only merges")

review_expectations = {
    "required_approving_review_count": 1,
    "dismiss_stale_reviews_on_push": True,
    "require_code_owner_review": True,
    "require_last_push_approval": True,
    "required_review_thread_resolution": True,
}
for key, expected in review_expectations.items():
    if review_pr.get(key) != expected:
        fail(f"review ruleset {key} must be {expected}")
if review_pr.get("allowed_merge_methods") != ["squash"]:
    fail("review ruleset must stay squash-only")

owner_update_rule = owner_updates["rules"][0]
if owner_update_rule != {"type": "update"}:
    fail("owner-updates ruleset must use GitHub's canonical update rule without fetch-and-merge parameters")

WEEKLY_VALIDATOR_RULE = {
    "matchManagers": ["custom.regex"],
    "matchFileNames": ["scripts/validate-renovate.sh"],
    "matchDepNames": ["renovate", "node"],
    "matchUpdateTypes": ["minor", "patch"],
    "groupName": "weekly validator constants",
    "schedule": ["* 0-5 * * 2"],
    "rebaseWhen": "behind-base-branch",
    "minimumReleaseAge": "3 days",
    "minimumReleaseAgeBehaviour": "timestamp-required",
    "automerge": True,
    "platformAutomerge": False,
    "automergeType": "pr",
    "automergeStrategy": "squash",
}


def automerge_true_paths(node, path="renovate.json"):
    if isinstance(node, dict):
        for key, value in node.items():
            child = f"{path}.{key}"
            if key == "automerge" and value is True:
                yield child
            yield from automerge_true_paths(value, child)
    elif isinstance(node, list):
        for idx, value in enumerate(node):
            yield from automerge_true_paths(value, f"{path}[{idx}]")


def group_rule_index(rules, group_name):
    return next((idx for idx, rule in enumerate(rules) if rule.get("groupName") == group_name), None)


renovate = load_json("renovate.json")
if renovate.get("automerge") is not False:
    fail("renovate.json top-level automerge must stay false")
package_rules = renovate.get("packageRules", [])
weekly_indexes = [idx for idx, rule in enumerate(package_rules) if rule == WEEKLY_VALIDATOR_RULE]
if len(weekly_indexes) != 1:
    fail("renovate.json must hold the weekly validator constants rule exactly once, as the test defines it")
else:
    weekly_index = weekly_indexes[0]
    if list(automerge_true_paths(renovate)) != [f"renovate.json.packageRules[{weekly_index}].automerge"]:
        fail("only the weekly validator constants rule may enable automerge in renovate.json")
    for idx, rule in enumerate(package_rules):
        if idx != weekly_index and rule.get("automerge") is not False:
            fail(f"renovate package rule {idx + 1} must set automerge to false")
    pinned_index = group_rule_index(package_rules, "pinned CI tool constants")
    monthly_index = group_rule_index(package_rules, "monthly cargo-binstall installer")
    if pinned_index is None or monthly_index is None:
        fail("renovate.json must keep the pinned CI tool constants and monthly cargo-binstall installer rules")
    elif not (pinned_index < weekly_index and pinned_index < monthly_index):
        fail("the weekly and monthly rules must follow the pinned CI tool constants rule, because a later rule replaces its group and automerge")

PINNED_DOWNLOAD_FILES = [
    "installer/archive-pins.json",
    "installer/linux-code-pins.json",
    "installer/linux-package-pins.json",
    "installer/bootstrap-toolchain.tsv",
    "installer/homebrew_bootstrap.go",
    "nvim/mason-registry/lock.json",
]
CUSTOM_MANAGER_FILE_PATTERNS = sorted([
    r"/^\.github/workflows/test\.yml$/",
    r"/^\.github/workflows/installer-engine\.yml$/",
    r"/^scripts/validate-renovate\.sh$/",
    r"/^installer/archive-pins\.json$/",
    r"/^installer/linux-code-pins\.json$/",
    r"/^installer/linux-package-pins\.json$/",
    r"/^installer/bootstrap-toolchain\.tsv$/",
    r"/^installer/homebrew_bootstrap\.go$/",
    r"/^nvim/mason-registry/lock\.json$/",
])
RENOVATE_PRESETS = {
    "config:recommended",
    "helpers:pinGitHubActionDigests",
    ":dependencyDashboard",
    ":semanticCommits",
    ":timezone(Etc/UTC)",
}
GATE_KEYS = {"packageRules", "dependencyDashboardApproval", "automerge"}


def json_nodes(node, path=()):
    yield path, node
    if isinstance(node, dict):
        for key, value in node.items():
            yield from json_nodes(value, path + (key,))
    elif isinstance(node, list):
        for idx, value in enumerate(node):
            yield from json_nodes(value, path + (idx,))


def weakens_pin_approval(node):
    return any(
        isinstance(value, dict)
        and (
            ("dependencyDashboardApproval" in value and value["dependencyDashboardApproval"] is not True)
            or ("automerge" in value and value["automerge"] is not False)
        )
        for _, value in json_nodes(node)
    )


def normalized_file_matcher(name):
    return re.sub(r"/+$", "", re.sub(r"^(\./)+", "", name.lower()))


def is_file_pattern(name):
    return not re.fullmatch(r"[A-Za-z0-9._/-]+", name) or bool(re.search(r"^/|//|(^|/)\.\.?(/|$)", name))


def reaches_pinned_file(rule):
    matchers = rule.get("matchFileNames")
    if matchers is None:
        return True
    pinned = [name.lower() for name in PINNED_DOWNLOAD_FILES]
    for matcher in matchers:
        prefix = normalized_file_matcher(matcher)
        if is_file_pattern(matcher) or any(name == prefix or name.startswith(prefix + "/") for name in pinned):
            return True
    return False


def pin_approval_gate_failures(config):
    problems = []
    rules = config.get("packageRules") or []
    for path, _ in json_nodes(config):
        if path and path[-1] in GATE_KEYS and not (len(path) == 1 or (len(path) == 3 and path[0] == "packageRules")):
            problems.append(f"{'.'.join(map(str, path))} may only appear at the top level or in a top-level package rule")
    if weakens_pin_approval({key: value for key, value in config.items() if key != "packageRules"}):
        problems.append("a setting outside packageRules weakens the pin approval or enables automerge")
    approval_rules = [
        rule for rule in rules
        if sorted(rule.get("matchFileNames") or []) == sorted(PINNED_DOWNLOAD_FILES)
        and sorted(key for key in rule if key.startswith(("match", "exclude"))) == ["matchFileNames"]
        and rule.get("dependencyDashboardApproval") is True
        and rule.get("enabled") is not False
    ]
    if not approval_rules:
        problems.append("one package rule must require dashboard approval for exactly the pinned download files")
    for idx, rule in enumerate(rules):
        if reaches_pinned_file(rule) and weakens_pin_approval(rule):
            problems.append(f"package rule {idx + 1} reaches a pinned download file and weakens the approval or enables automerge")
    if (config.get("vulnerabilityAlerts") or {}).get("enabled") is not False:
        problems.append("vulnerabilityAlerts must stay disabled, because its PRs skip dashboard approval")
    if config.get("osvVulnerabilityAlerts") is True:
        problems.append("osvVulnerabilityAlerts must stay off, because its PRs skip dashboard approval")
    for path, node in json_nodes(config):
        if path and path[-1] == "extends":
            for preset in node if isinstance(node, list) else [node]:
                if preset not in RENOVATE_PRESETS:
                    problems.append(f"preset {preset} is not reviewed for the pin approval gate")
    patterns = sorted({
        pattern
        for manager in config.get("customManagers") or []
        for pattern in [*(manager.get("managerFilePatterns") or []), *(manager.get("fileMatch") or [])]
    })
    if patterns != CUSTOM_MANAGER_FILE_PATTERNS:
        problems.append("customManagers must match exactly the reviewed pinned files, as anchored literal patterns")
    return problems


for message in pin_approval_gate_failures(renovate):
    fail(f"renovate.json pin approval gate: {message}")

settings = pathlib.Path(".github/settings.yml").read_text(encoding="utf-8")
for snippet in (
    "allow_merge_commit: false",
    "allow_squash_merge: true",
    "allow_rebase_merge: false",
    "delete_branch_on_merge: true",
    "Branch protection is deliberately absent",
):
    if snippet not in settings:
        fail(f".github/settings.yml missing {snippet}")
for workflow in pathlib.Path(".github/workflows").glob("*.yml"):
    text = workflow.read_text(encoding="utf-8")
    if "pull_request_target:" in text:
        fail(f"{workflow} must not use pull_request_target")
    if "permissions:\n  contents: read" not in text:
        fail(f"{workflow} must declare read-only contents permission")
    if workflow.name != "release.yml":
        parsed_workflow = json.loads(subprocess.run(
            ["ruby", "-ryaml", "-rjson", "-e", "puts JSON.dump(YAML.safe_load(File.read(ARGV[0]), aliases: true))", str(workflow)],
            check=True, capture_output=True, text=True,
        ).stdout)
        for job_id, job in (parsed_workflow.get("jobs") or {}).items():
            for step_number, step in enumerate(job.get("steps") or [], start=1):
                if str(step.get("uses", "")).startswith("actions/checkout@") and (step.get("with") or {}).get("persist-credentials") is not False:
                    fail(f"{workflow} job {job_id} step {step_number}: checkout must set persist-credentials: false; only release.yml pushes the release tag with the checkout credential")
    for line_number, line in enumerate(text.splitlines(), start=1):
        parsed = external_action_ref(line)
        if parsed and not re.fullmatch(r"[0-9a-f]{40}", parsed[1]):
            fail(f"{workflow}:{line_number} external action {parsed[0]} must use a full lowercase 40-hex commit SHA")

makefile = pathlib.Path("Makefile").read_text(encoding="utf-8")
for target in ("test-bootstrap", "test-installer"):
    if target not in makefile.split("ci:",1)[1].splitlines()[0]:
        fail(f"canonical ci gate is missing {target}")

script = pathlib.Path("scripts/apply-repo-safeguards.sh")
script_text = script.read_text(encoding="utf-8")
for forbidden in (
    "upsert_ruleset",
    "try_gh_api",
    'gh_api PATCH "repos/$repo"',
    'gh_api_json_file PUT "repos/$repo/branches/main/protection"',
    'gh_api_json_file PUT "repos/$repo/rulesets/$integrity_id" "$snapshot/',
    'gh_api_json_file PATCH "repos/$repo/branches/main/protection/required_status_checks" "$snapshot/',
    'gh_api_json_file PUT "repos/$repo/actions/permissions" "$snapshot/',
    'gh_api_json_file PUT "repos/$repo/rulesets/$(jq -r .integrity_ruleset_id "$preflight_dir/manifest.json")" "$integrity_ruleset"',
):
    if forbidden in script_text:
        fail(f"apply-repo-safeguards.sh retains unsafe broad mutation path: {forbidden}")

if failures:
    for message in failures:
        print(f"FAIL: {message}")
    sys.exit(1)

print("OK")
PY
