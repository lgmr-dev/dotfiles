# Branch protection

The files in [`.github/rulesets/`](../../.github/rulesets/) hold the desired
protection of `main`. A checked-in file does not prove the live settings.

## Rulesets

| Ruleset | Bypass | Rules |
|---|---|---|
| `Protect main: integrity` | None | Required checks, pull requests, squash merges, linear history, no deletion or force push, no CodeQL error alert or security alert of high or higher severity |
| `Protect main: review` | The owner, on pull requests | One approval, stale approvals dismissed on push, code owner review, approval of the last push, resolved threads |
| `Protect main: owner updates` | The owner, on pull requests | Only the owner updates `main` |

Keep the layers separate. A review bypass must never bypass the integrity
checks.

Since 2026-11-03, only the integrity ruleset is active on GitHub. The owner
disabled the other two.

Automation uses its own GitHub App or bot identity without the administration
permission. One exception exists: the owner's scheduled maintenance agent
merges with the owner's credentials, and only while the review and
owner-updates rulesets are disabled. It never uses `--admin` or a bypass.
[Who merges pin PRs](supply-chain.md#who-merges-pin-prs) says which PRs it
merges.

The Renovate App merges its weekly validator-constants PR with its own
identity. It has read-only administration permission and no bypass. When the
owner-updates ruleset is active, it cannot update `main`.

The integrity and review rulesets keep
`require_extra_approval_for_unattributed_changes: true`. The live API returns
this field, but the official API reference does not list it. Treat a missing or
false live value as drift.

## Required checks

[`.github/check-identities.json`](../../.github/check-identities.json) lists the
names of the required checks. Static tests compare them with the jobs that the
workflows emit. The `stage` value names the format that the helper scripts
read. It does not tell you the live state.

To change the required checks:

1. Get each new check green on the exact head of the PR.
2. With the owner's approval, replace the required checks in the integrity
   ruleset and in the classic branch protection. Keep all other rules.
3. Read back both layers. The owner decides about the merge.
4. After the merge, and only while all three rulesets are active, run
   `scripts/apply-repo-safeguards.sh` on `main`. Its preflight fails when a
   ruleset is disabled.

Do not add no-op jobs and do not disable checks to get past this.

## Helper scripts

Run each script from a clean checkout of the live `main`. Run
`--preflight-only` first. It reads the live state and changes nothing. Apply
only with the owner's approval. `--help` describes snapshots and recovery.
Keep the snapshot of a successful apply until an independent readback is
complete.

- `scripts/apply-repo-safeguards.sh` sets Actions SHA pinning and the required
  checks of both layers.
- `scripts/apply-github-security.sh` sets private vulnerability reporting,
  immutable releases, CodeQL default setup and the CodeQL merge rule.

When the live state differs from what a script expects, review a fix first. Do
not delete or overwrite unknown policy to make a preflight pass.
