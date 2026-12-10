# Supply chain

A package name or a version string never proves the bytes that setup
installs.

## Pins

- [`installer/archive-pins.json`](../../installer/archive-pins.json): the
  private archives, with URL, version and SHA-256.
- [`installer/linux-code-pins.json`](../../installer/linux-code-pins.json): the
  VS Code DEB for Linux.
- [`scripts/archive-pin-updates.json`](../../scripts/archive-pin-updates.json):
  for each archive, whether the pin bot updates it or a person does.

## What each source trusts

| Source | Integrity check |
|---|---|
| Private archives and the Go bootstrap | The pinned SHA-256, checked before extraction. |
| APT and Homebrew packages | The trust model of the package manager. |
| Claude Code, Codex, Copilot, OpenCode and Pi | No pin: the latest vendor release. npm checks the registry integrity hash. A Homebrew cask installs with `--require-sha`. Setup accepts only the reviewed cask contract: tap `homebrew/cask`, a SHA-256, one `binary` artifact, optional generated completions, a zap with only `trash` and `rmdir`, and `depends_on` with only `macos`. |
| Kiro CLI, VS Code on macOS and Zen on Linux | The pinned SHA-256 for the first install. Then the vendor updater changes the copy in place, and setup keeps the recorded fingerprint. |
| Windows Build Tools and VC++ runtime | The pinned bootstrapper and its Microsoft Authenticode signature. Build Tools then gets Microsoft's signed servicing packages, which the pin does not fix. |
| T3 Code background service | T3 checks the download of `t3 service install` against the SHA-256 list of the upstream release, not against a pin of this checkout. |
| T3 Code on Windows | The pinned SHA-256 of the installer. The `T3 Tools Inc` Authenticode signature on the installer, the main executable and the uninstaller. |
| T3 Code on macOS | The Homebrew cask, and a `codesign` check of the bundle ID and the Developer ID team. |
| Sentinel | The commit of an immutable release tag. See [Sentinel release](#sentinel-release). |
| GitHub Actions | Full commit SHAs. Containers use digests. |

The Windows builds of Gersemi and clang-format are unsigned. Only their SHA-256
pins prove them.

Go telemetry ignores `GOENV=off`. The Go bootstrap gives the compiler a private
`HOME` and `XDG_CONFIG_HOME`.

## Sentinel release

Setup installs the latest Sentinel release that the GitHub API reports, so the
trust moves to the Sentinel release process. Setup accepts only a published,
immutable `vX.Y.Z` release. Immutable releases keep each tag on its commit. A
tag ruleset lets only the owner create, move or delete a `v*` tag. An existing,
healthy install moves to a new release only through **Update tools**.

`installer/sentinel.go` pins a floor release, the oldest supported release, and
its commit. Setup refuses a latest release that is older than the floor. For an
existing install at or above the floor, a failed lookup, a downgrade or a tag
that now names another commit keeps the installed release. When the lookup fails
for an install older than the floor, setup installs the floor. It fetches the
floor commit if it has no verified copy. Removal uses the floor for an install
older than the floor or without a record.

When `GITHUB_TOKEN` is set, setup sends it only to `https://api.github.com`.
Setup never writes the token.

## Archive pin proposals

The daily [pin workflow](../../.github/workflows/agent-cli-pins.yml) runs
[`scripts/update-agent-cli-pins.py`](../../scripts/update-agent-cli-pins.py).
The workflow never merges. It pushes as a GitHub App, so that its push starts
the required checks. The script changes only the version, the URL and the
SHA-256, and never a major version. Any other layout change stops that tool
for manual review. Of the agent CLIs, the selections install only the T3, Muse
Code and Kiro CLI pins. The vendor checks:

| Tool | Check |
|---|---|
| Claude Code | The release manifest has a valid signature from the fixed Anthropic release key. Each npm package matches its SHA-512 integrity, and its binary matches the signed checksum. |
| Codex | Each npm package matches its SHA-512 integrity and contains the pinned commands and files. |
| Copilot CLI | Each asset matches its GitHub release digest and `SHA256SUMS.txt`, and contains one executable. The release is at least three days old. |
| Kiro CLI | Each file matches the size and SHA-256 in the current Kiro manifest. The pin records the fixed-version URL. |
| Muse Code | Each file matches the size and SHA-256 in the manifest that the `muse-stable` channel names. |
| GitHub recipes | Each asset matches its published SHA-256 and the installed layout. The release is at least three days old. |

[`scripts/archive-pin-updates.json`](../../scripts/archive-pin-updates.json)
lists the GitHub recipes and the manual exceptions.

Renovate has no source for Build Tools, the VC++ runtime and the Neovim plugin
lock.
[Update a manual pin](../RELEASING.md#update-a-manual-pin) lists the pins that
a person updates.

To update the Ghostty DMG for macOS by hand, take the SHA-256 only from bytes
that the Sparkle EdDSA signature of the Ghostty appcast proves. Use the
`SUPublicEDKey` of the pinned app.

### Who merges pin PRs

A scheduled maintenance agent merges the PRs of the pin bot and Renovate for
the owner. It merges a bot PR without a change only when the bot verified each
tool. The required checks must also pass on a head that is current with `main`.

When a bot PR fails, the agent replaces it with its own PR. The agent never
pushes to a bot branch. It puts the `needs-owner` label on a PR that it cannot
fix.

The agent also handles each Renovate dashboard item under Pending Approval or
PR Closed (Blocked) that no bot PR covers: it opens its own PR for it.

Each PR of the agent verifies each new pin in one of these ways:

- For an agent CLI, its vendor check in
  [Archive pin proposals](#archive-pin-proposals) passes.
- The SHA-256 equals the digest that the publisher gives.
- For a pin that names a commit, the commit is the reference.
- For the Ghostty DMG, the Sparkle signature proves the bytes, as described
  above.

The PR moves coupled pins together and must pass the same native checks as a bot
PR. A major update also needs a review by a second AI model, and the agent
changes the code that the major update needs. The agent never approves a
dashboard item. It opens a `needs-owner` issue for an item that needs the owner
or that still fails after one fix.

[CLAUDE.md](../../CLAUDE.md#merges) has the rules for the weekly
validator-constants PR.
