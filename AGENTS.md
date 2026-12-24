# Dotfiles

## Commands

- Full local gate: `make ci`. On Windows: `.\test.ps1`.
- Static checks, lint and the configuration tests: `make test`. One area: a
  `test-*` target, for example `make test-nvim`.
- One static check: `bash tests/static/invariants_test.sh`.
- Installer tests: `make test-installer`.
- One Go test:
  `go -C installer test -run '^TestStateRejectsTargetMismatchAndEscapingRecovery$' .`
- Lint: `make lint`.
- Launchers and release scripts: `make test-bootstrap`.
- Renovate configuration: `make validate-renovate`.
- Release manifest and notes: `make release-check`.
- Privacy hooks: `make hooks`.
- Installer menu: `make setup`. Run it only when the task asks for it.

`make ci` needs the Go version in `installer/go.mod`, Ruby and Python. Some
optional checks skip with a message when their tool is missing. A skip is not a
pass.

`.github/check-identities.json` lists the checks that must pass on the final
head: one gate for each workflow. A gate fails when a selected job fails. A
native job can continue after a failed step, so read the result of each step.
A pull request can pass while the installer gate warns that Mac suites are
owed. The run on `main` must then prove them
([installer/README.md](installer/README.md#mac-suites)).

`scripts/ci-plan.py` selects the areas that a pull request runs. A path without
a rule selects all of them. Add a rule only when you know each suite that the
path affects. When a native test installs a new archive, add its root to
`ARCHIVE_ROOTS`. The full matrix, with the race detector on each platform, runs
daily and for each release.

## Safety

- Do not run native tests that change the host on a workstation.
  [installer/README.md](installer/README.md#native-tests) names the groups
  that are safe there.
- Do not delete state, journals, locks or receipts to get a clean install.
- Ownership comes only from a provider proof of a recorded operation. Equal
  bytes, a package name or an inventory difference never prove ownership.
- Removal deletes only owned, unchanged and unused resources.
- Never run a global autoremove. Never use Homebrew `--ignore-dependencies` or
  cask `--force`. Never purge an APT package.
- Never change kernel, sysctl, AppArmor, TCC, Gatekeeper or quarantine
  settings. Never sign vendor bytes again. Never change the login shell.
- Never write personal agent settings, credentials, models or sessions.
- Setup runs only from a local clone. Do not document a remote script that
  goes through a pipe into a shell.
- Each mutation needs a full preview and an explicit confirmation. End of
  input and keys typed early never approve.

## Merges

Merge and release publication belong to the owner, unless the owner gives
them to you.

The owner gives all Renovate work to the scheduled maintenance agent. This
work covers the bot PRs (the pins App and Renovate) and the PRs that replace
them. It also covers the PRs for the items of the Renovate dashboard.

Renovate automerges its weekly validator-constants PR through the integrity
ruleset. When the automerge does not occur, the agent can use one of two
paths. The agent reads the comments of the owner on
[PR #37](https://github.com/lgmr-dev/dotfiles/pull/37). It reads them at the
start of each run, immediately before each merge and after a watch resumes.
When the first line of a comment starts with `Pilot gate: fail`, the agent
merges nothing. It tells the owner and ends the run.

- Merge: the agent merges the weekly PR with `--match-head-commit` only when
  all of these conditions are true:
  - The PR is open 24 hours or more, green, current and not a draft.
  - The PR has no `stop-updating` label.
  - The last check that must pass completed more than 12 hours ago.
  - The newest `renovate/stability-days` status of its head is `success` from
    `renovate[bot]`.
- Replace: a check that must pass is still red after one rerun. The agent
  adds `stop-updating` to the weekly PR and makes it a draft. Then it reads the
  head again. It opens a replacement PR only for the same head with a red check
  that must pass. The replacement body records the weekly PR and that head SHA.
  It merges the replacement only while the weekly PR is open, a draft, labelled
  `stop-updating` and at that head SHA.

The agent never refreshes the weekly PR, because Renovate rebases it. When its
item shows on the Renovate dashboard, the agent tells the owner and does not
take it over. A weekly PR with `needs-owner` stays with the owner.

## Installer invariants

- `installer/resources.json` is the only dependency list. The planner is pure,
  and providers do the platform IO. A resource reaches a provider only through
  its platform binding.
- An approval binds the source, catalog, target, selection, state and observed
  artifacts. When one changes, show the review again. Never apply a stale plan.
- Save `Receipt.OperationID` and the provider intent before a mutation. Save
  the native result before the reply.
- Keep the first baseline through each update. Removal restores it.
- An unknown or pending observation never proves absence. It stays local to
  its resource.
- Resume uses the original executable and checkout. It never rebuilds old
  intent from current pins.
- Saved recipes, schemas and command encodings stay readable in the support
  window. Never change or rewrite them. Run a saved recipe again only to resume
  its own operation. A new recipe gets a new revision.
- `main` reads each state that any release from v1.2.0 (`supportFloor`) on can
  leave. Do not remove a reader. `retiredResources` lists the resources that
  only older states hold.
- State is strict schema-1 JSON. An unknown field fails and does not change the
  file.
- Constructors are pure. Read the platform, known folders and environment
  variables at the process boundary. On Windows, get known folders from the
  system, never from `HOME`.
- Retained resources keep their dependencies. Do not disable the retained
  closure to stop a configuration leak.
- A native worker holds the provider lock until its child exits. A background
  worker never reads a password. The controller asks one time, in the
  foreground.
- Verify each archive checksum before extraction. Never weaken a payload
  fingerprint to accept a vendor update. Exception: an archive binding marked
  `self_updating` keeps its recorded fingerprint and accepts vendor updates in
  place.
- Update applies the pins of the checkout, with these exceptions. Sentinel
  and the npm agent CLIs get their latest release. The Homebrew agent CLIs get
  the latest release in the local Homebrew metadata.
- The apply log is a record, not evidence.

## Sentinel

- Dotfiles runs the Sentinel installer from a verified checkout of the release
  commit. It does not copy or edit Sentinel files.
- `integration.sentinel` and the `skills.sentinel-*` resources exist only to
  release the records of dotfiles 1.0. Do not add behavior to them.

## Changes

- A new editor plugin changes its spec and `nvim/lazy-lock.json` together.
- A new LSP, formatter or parser changes `tests/nvim/language_matrix.lua`, the
  plugin configuration and the strict smoke fixture.
- A new hidden native dependency goes into the catalog with its platform
  bindings.
- Never edit a generated file. Change its source and run its generator.
- When a key, command, configuration path or platform changes, change the
  README cheat sheet in the same change.
- No global key binding uses a bare `Alt+h`, `Alt+j`, `Alt+k`, `Alt+l` or
  `Alt+C`. Neovim and fzf own them.
- Do not pin applications to AeroSpace workspaces.
- Archive and Linux Code DEB pins change only with review and native runtime
  proof.
- Do not suppress `PSUseSingularNouns`.
- Other distributions, Linuxbrew, musl and Intel macOS are out of scope.

## Tests

- Git fixtures remove inherited `GIT_*` variables.
- Shell tests use the `configureShellProfiles` output.
- Terminal tests use real PTY and ConPTY sessions.
- Cross-compilation is not native proof. A native lifecycle on a disposable
  runner is the highest proof.
- Do not raise the 30-minute Go race limit, the 3-minute macOS desktop launch
  limit or the 120-second Swift launcher wait without native timing evidence.

## Releases

- Follow `docs/RELEASING.md`.
- The rulesets in `.github/rulesets/` do not prove the live GitHub settings.
