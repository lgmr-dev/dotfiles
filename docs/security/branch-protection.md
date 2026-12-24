# Branch protection

The files in [`.github/rulesets/`](../../.github/rulesets/) hold the desired
protection of `main` and of the release tags. A checked-in file does not prove
the live settings.
The [Probot Settings app](https://probot.github.io/apps/settings/) applies
`.github/settings.yml`, which holds no branch protection.

## Rulesets

| Ruleset | Bypass | Rules |
|---|---|---|
| `Protect main: integrity` | None | Required checks, pull requests, squash merges, linear history, no deletion or force push, no CodeQL error alert or security alert of high or higher severity |
| `Protect main: review` | The owner, on pull requests | One approval, stale approvals dismissed on push, code owner review, approval of the last push, resolved threads |
| `Protect main: owner updates` | The owner, on pull requests | Only the owner updates `main` |
| `Protect release tags` | None | No update or deletion of a `v*` tag |

Keep the layers separate. A review bypass must never bypass the integrity
checks.

The release tag ruleset does not block a new tag, because the release
workflow pushes the tag with the workflow token.

The commands in step 4 below read the live rulesets and the classic branch
protection.

Automation uses its own GitHub App or bot identity, with no write access to
administration. One exception exists: the owner's scheduled maintenance agent
merges with the owner's credentials, and only while the review and owner-updates
rulesets are disabled. It never uses `--admin` or a bypass. [Who merges pin
PRs](supply-chain.md#who-merges-pin-prs) says which PRs it merges.

The Renovate App merges its weekly validator-constants PR with its own
identity. It has read-only administration permission and no bypass. When the
owner-updates ruleset is active, it cannot update `main`, and the maintenance
agent tells the owner.

The integrity and review rulesets keep
`require_extra_approval_for_unattributed_changes: true`. The live API returns
this field, but the official API reference does not list it. Treat a missing or
false live value as drift.

## Required checks

[`.github/check-identities.json`](../../.github/check-identities.json) lists the
names of the required checks. Each one is the gate of a workflow. It passes only
when the plan and each selected job pass. One exception exists: on a pull
request, the installer gate passes with a warning when GitHub supplies no Mac in
time ([Mac suites](../../installer/README.md#mac-suites)). The macOS quality
tests are one of these suites, thus `quality gate` covers only Linux and
Windows. The `stage` value names the format
that the helper scripts read. It does not tell you the live state.

To change the required checks:

1. On the exact head of the PR, get a successful run from GitHub Actions for
   each new check.
2. Save the live settings of the integrity ruleset and of the classic branch
   protection, when it is set, so that you can restore them.
3. With the owner's approval, replace the required checks in the integrity
   ruleset, and in the classic branch protection when it is set. Keep all
   other rules, also strict mode.
4. Read back each layer that is set. Make sure that strict mode is on, that
   GitHub Actions is the source of each required check and that each new check
   gates the PR. The owner decides about the merge. These commands only read.
   The last one returns HTTP 404 when classic branch protection is not set.

   ```bash
   gh api repos/lgmr-dev/dotfiles/rulesets --jq '.[] | {id, name, enforcement}'
   id=$(gh api repos/lgmr-dev/dotfiles/rulesets \
     --jq '.[] | select(.name == "Protect main: integrity") | .id')
   gh api "repos/lgmr-dev/dotfiles/rulesets/$id"
   gh api repos/lgmr-dev/dotfiles/branches/main/protection
   ```

5. After the merge, start `test.yml` and `installer-engine.yml` on `main` with
   `gh workflow run`. When the gates of both runs pass, run
   `scripts/apply-repo-safeguards.sh` on `main`. The script stops unless all
   three `main` rulesets are active and classic branch protection is set. Skip
   this step while that is not true.

Do not add no-op jobs and do not disable checks to get past this.

## Helper scripts

From a clean checkout of the live `main`, run each script with
`--preflight-only` first. Apply only with the owner's approval. `--help`
describes snapshots and recovery. Keep the snapshot of a successful apply until
an independent readback is complete.

The scripts are `scripts/apply-repo-safeguards.sh` and
`scripts/apply-github-security.sh`.

When the live state differs from what a script expects, review a fix first. Do
not delete or overwrite unknown policy to make a preflight pass.
