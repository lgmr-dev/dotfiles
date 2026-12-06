# Branch protection

The reviewed policy protects `main` with three repository rulesets and a classic
required-check fallback. This document describes the desired policy and the
installer cutover. On 2026-10-11, after explicit owner authorization and all 23
checks passing at `45b8b38`, both required-check lists were changed from 12 to 23.
Independent readback confirmed strict mode and Actions app `15368` in both
layers, with unrelated policy preserved. Release remains an owner action. The
owner gives the merge of bot PRs, of the PRs that replace them and of the PRs
for the Renovate dashboard items to the scheduled maintenance agent in
[archive pin proposals](supply-chain.md#archive-pin-proposals).
Exception: Renovate merges its weekly validator-constants PR itself through the
integrity ruleset. After one rerun with a red required check, the agent replaces
that PR. The agent merges it with `--match-head-commit` only when all of these
conditions are true: (1) the PR is open 24 hours or more. (2) It is green and
current. (3) The newest `renovate/stability-days` status of its head is
`success` from `renovate[bot]`. (4) Its last required check completed more than
12 hours ago. (5) No comment of the owner's login on the pull request that added
this exception starts with `Pilot gate: fail`. The agent never refreshes it:
Renovate rebases it. A weekly PR with `needs-owner` stays with the owner.
Historical rollout evidence and the former Nix/chezmoi procedure remain
in the [pre-retirement guide at an immutable commit](https://github.com/lgmr-dev/dotfiles/blob/2ae8f3960e198bb12854627e980ad1903723e086/docs/security/branch-protection.md).

| Layer | Bypass | Purpose |
| --- | --- | --- |
| `Protect main: integrity` | None | Strict required checks, PRs, squash-only merges, linear history, no deletion or force pushes, and CodeQL error/high-security protection. |
| `Protect main: review` | Organization admin (the owner), on pull requests only | One approval, CODEOWNER review, stale-review dismissal, last-push approval and resolved threads. |
| `Protect main: owner updates` | Organization admin (the owner), on pull requests only | Only the owner can update `main`; branch/PR automation cannot merge. |

Live state: since 2026-11-03 only `Protect main: integrity` is active. The
review and owner-updates layers are disabled on GitHub. The files in
`.github/rulesets/` keep the desired policy.

Keep these layers separate: review bypass must never bypass the integrity checks.
Routine automation must use a separate GitHub App or bot identity without
administration permission, not the owner's credentials. The one exception is the
owner's scheduled maintenance agent. It merges bot PRs, the PRs that replace
them and the PRs for the Renovate dashboard items, with the owner's credentials
only while the review and owner-updates
layers are disabled. It never uses an administration action, `--admin` or a
bypass. Branch protection does not prevent the organization owner from
deleting the repository.

Exception: Renovate merges the weekly validator-constants PR with its own App
identity. The Renovate App has read-only administration permission, which the
App requests at installation, and no bypass. The integrity layer gates the
merge. When the review layer is active, the merge waits for its requirements.
When the owner-updates layer is active, the App cannot update `main`, and the
agent notifies the owner.

The integrity and review payloads explicitly preserve the live API's
`require_extra_approval_for_unattributed_changes: true`. GitHub documents the
[additional approval setting for unattributed Copilot pull requests](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets#additional-approval-for-unattributed-copilot-pull-requests)
as enabled by default on existing/new rulesets and ineffective at zero required
approvals. The exact REST key is confirmed by live GET responses, but is absent
from the current official OpenAPI/reference; its write acceptance still requires
authorized apply/readback. Keep the observed restriction, and treat a missing or
false live value as drift rather than ignoring the field. Historical recovery
still compares against its original committed policy, including older payloads
without this field.

## Required checks and the completed cutover

[`.github/check-identities.json`](../../.github/check-identities.json) is the
exact context-name source. Schema 3 has stage
`installer-required-pending-apply` and records the former 12 names in
`legacyEmitted` solely to validate the live transition and recovery. Retired
workflows no longer emit compatibility jobs.
The stage name identifies the checked-in transition format consumed by the
safeguard/recovery validators; it is not a live-status indicator. The authorized
initial apply and readback are complete. Subsequent heads still require all 25
checks to pass; an earlier successful head never certifies later corrections.
A later change to the required set uses the same steps as the cutover below.

The new policy requires 25 real jobs from GitHub Actions app `15368`:

- `ubuntu`, `macos` and `windows` configuration/quality jobs in `test.yml`;
- four `core` jobs, two `core packages` jobs (macOS and Windows), fresh
  Homebrew and Apple developer tools, two Debian APT, two Ubuntu APT and two
  Windows vendor jobs in `installer-engine.yml`;
- four `Neovim lifecycle` and four `Desktop lifecycle` jobs in that same workflow.

The checked-in integrity ruleset and classic payload generated by the helper use
this identical set. Static tests expand the actual workflow matrices and compare
the emitted names against the policy. Native lifecycle jobs remain required;
unit tests, cross-compilation or a successful job on an earlier commit cannot
replace them.

The initial cutover required a separately authorized maintainer action **before
merging the retirement PR**; that action is complete. Removing old workflows while retaining their
live required names would block that PR. The safeguard helper cannot perform
this first change because it deliberately requires the reviewed policy to be
committed on exact live `main`.

1. Finish review and require every new canonical check to pass on the exact PR
   head. Verify each check's head SHA, successful conclusion and GitHub Actions
   identity; moving the head invalidates that evidence.
2. With explicit owner authorization, replace only the required-context sets in
   both the integrity ruleset and classic protection with the reviewed new set.
   Preserve strict checks, app IDs, review/owner restrictions, CodeQL and
   `sha_pinning_required: true`. Retain the prior policy for recovery.
3. Read back both layers and verify that the reviewed PR is gated by every new
   check. The owner then decides whether to merge; this document grants no merge
   authority. Do not use no-op compatibility jobs or temporarily disable checks.
4. After merge, require successful `test.yml` and `installer-engine.yml` runs on
   the exact merged `main` SHA, then use the helper below to audit/reconcile the
   committed policy.

The initial live policy write was a separately authorized owner action. Release
certification also compares the live required set with the canonical policy and
refuses the old set; see [RELEASING.md](../RELEASING.md).

## Exact-main safeguard helper

From a clean checkout of exact live `main`, first run the read-only preflight.
Run apply only when separately authorized:

```bash
scripts/apply-repo-safeguards.sh --preflight-only lgmr-dev/dotfiles
scripts/apply-repo-safeguards.sh lgmr-dev/dotfiles
```

The helper requires the matching GitHub origin, public repository, three unique
active rulesets, reviewed merge/security policy, and unchanged review/owner
payloads. It accepts a coherent former or new required-context stage; both stages
must already have Actions SHA pinning enabled. Mixed or unexpected live policy
fails before any write.

Proof comes from successful push/manual `test.yml` and `installer-engine.yml`
runs on exact live `main`, with all expected jobs bound to the selected run and
GitHub Actions app `15368`. This is the main-policy proof boundary. Cache-free
first-attempt native evidence of the release commit is a separate
release-certification requirement.

Two complete live captures detect concurrent changes. After the second capture,
the helper loads policy from exact committed Git objects, verifies matching local
sources, builds and validates private transaction files, and makes them read-only.
Only those frozen bytes supply its three writes: Actions permissions, integrity
required checks and classic required checks. Other policy is verified unchanged.
Postflight checks the readback and repeats the exact-main/source boundary.

The original state is saved with private permissions under
`.git/dotfiles-safeguards/recovery.*` before mutation. Failed apply/readback
attempts restore all three resources and verify the former state. Retain a
successful apply's snapshot until independent readback is complete. For manual
recovery, use the exact path printed by the command:

```bash
scripts/apply-repo-safeguards.sh --restore '/exact/snapshot/path' lgmr-dev/dotfiles
```

Restore freezes every consumed snapshot file before validation or publication.
It validates repository, unique ruleset ID, stage, app IDs, full and narrow
classic policy, Actions policy and all cross-file identities against the exact
captured commit, which must still be live `main`. Missing, altered, mixed-stage
or unavailable source data fails before writes. It never substitutes current
worktree metadata for the captured policy. New captures use schema 2 with
`test`/`engine` run identities; historical schema-1 captures and their schema-2
check metadata retain their original restore validation. A snapshot is not an
authorization to overwrite policy after `main` has moved.

`.github/settings.yml` deliberately has no `branches` key. Probot Settings must
not independently change the classic check set during this transaction. The
static guard parses YAML, including aliases, inline forms and `null`.

## GitHub security

Security configuration has a separate fail-closed path:

```bash
scripts/apply-github-security.sh --preflight-only lgmr-dev/dotfiles
scripts/apply-github-security.sh lgmr-dev/dotfiles
```

The desired posture enables private vulnerability reporting and immutable releases.
CodeQL default setup scans exactly GitHub Actions, Go and Python with
default queries. Shell, PowerShell and Lua remain covered by their focused gates.
The integrity rule blocks CodeQL error-level alerts and high/critical security
alerts, with no bypass.

The security helper requires successful analyses for all three languages on
exact live `main` before publishing that rule. If setup must change, it requests
the analysis run and stops; rerun only after that exact-head proof succeeds.
Resolve the required-check cutover first so the reviewed integrity payload
matches live policy. Security apply snapshots its integrity change under
`.git/dotfiles-github-security/recovery.*`, verifies readback and restores on
failure. Its printed `--restore` command is the recovery entrypoint.

## Readback

Run `make test-static` for local policy contracts. An authorized maintainer can
inspect the live boundary without changing it:

```bash
jq '.stage, .required' .github/check-identities.json
gh api repos/lgmr-dev/dotfiles/rulesets \
  --jq '.[] | {id,name,enforcement}'
# Use the unique integrity ID returned above.
gh api repos/lgmr-dev/dotfiles/rulesets/INTEGRITY_ID
gh api repos/lgmr-dev/dotfiles/branches/main/protection/required_status_checks
gh api repos/lgmr-dev/dotfiles/actions/permissions
gh api repos/lgmr-dev/dotfiles/private-vulnerability-reporting
gh api repos/lgmr-dev/dotfiles/immutable-releases
gh api repos/lgmr-dev/dotfiles/code-scanning/default-setup
gh api 'repos/lgmr-dev/dotfiles/code-scanning/analyses?ref=refs/heads/main&tool_name=CodeQL'
```

Compare exact names and app IDs in both required-check layers, strict mode,
Actions SHA pinning, bypass actors, unchanged review/owner rules and exact-head
CodeQL analysis. A prior readback is historical evidence, not proof of current
live state. Unexpected drift needs an independently reviewed correction; do not
delete duplicates or overwrite unfamiliar policy to make preflight pass.
