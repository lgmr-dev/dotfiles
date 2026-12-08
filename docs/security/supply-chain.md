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
| APT and Homebrew packages | The trust model of the package manager. Setup owns only what its own transaction installed. |
| Windows Build Tools and VC++ runtime | The pinned bootstrapper and its Microsoft Authenticode signature. Build Tools then gets Microsoft's signed servicing packages, which the pin does not fix. |
| T3 Code on Windows | The pinned SHA-256 and the `T3 Tools Inc` Authenticode signature on the installer, the app and the uninstaller. |
| T3 Code on macOS | The Homebrew cask, and a `codesign` check of the bundle ID and the Developer ID team. |
| Sentinel | The commit of an immutable release tag. See [Sentinel release](#sentinel-release). |
| GitHub Actions | Full commit SHAs. Containers use digests. |

The Windows builds of Gersemi and clang-format are unsigned. Only their SHA-256
pins prove them.

## Sentinel release

Sentinel has no pin. Setup asks the GitHub API for the latest release, so the
trust moves to the Sentinel release process. Immutable releases keep each tag on
its commit. A tag ruleset lets only the owner create, move or delete a `v*`
tag. An existing, healthy install moves to a new release only through
**Update tools**.

When `GITHUB_TOKEN` is set, setup sends it only to `https://api.github.com`.
A redirect to another host does not get it. Setup never writes the token.

## Archive pin proposals

The daily [pin workflow](../../.github/workflows/agent-cli-pins.yml) runs
[`scripts/update-agent-cli-pins.py`](../../scripts/update-agent-cli-pins.py).
The script docstring lists the vendor check of each agent CLI. The workflow
opens one grouped PR with each verified update. The PR must pass the native
checks that protect `main`. The workflow never merges.

The bot stays in the pinned major version, never moves a pin back and skips
prereleases. A GitHub recipe release and a Copilot release must be three days
old. The workflow pushes with the
GitHub App in `AGENT_PINS_APP_CLIENT_ID` and `AGENT_PINS_APP_PRIVATE_KEY`, so
that its push starts the required checks.

Renovate lists each new release of a pin under Pending Approval on its
dashboard. Do not approve these items: Renovate cannot verify the checksums.
Renovate has no source for Build Tools, the VC++ runtime and the Neovim plugin
lock. A person reviews those.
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

The agent also clears the Renovate dashboard. For each item under Pending
Approval or PR Closed (Blocked) that no bot PR covers, it opens its own PR.

Each PR of the agent verifies each new pin in one of these ways:

- The SHA-256 equals the digest that the publisher gives.
- For a pin that names a commit, the commit is the reference.
- For the Ghostty DMG, the Sparkle signature proves the bytes, as described
  above.

The PR moves coupled pins together and must pass the same native checks as a
bot PR. A major update also needs a review by a second AI model, and the agent changes
the code that the major update needs. The agent never approves a dashboard
item. It opens a `needs-owner` issue for an item that needs the owner or that
still fails after one fix.

Renovate merges its weekly validator-constants PR itself. The conditions for
the agent to replace and merge that PR are in
[CLAUDE.md](../../CLAUDE.md#merges).
