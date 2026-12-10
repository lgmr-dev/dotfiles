# Releasing dotfiles

A merge that changes `version` in `release/manifest.json` starts
[release.yml](../.github/workflows/release.yml), which certifies and publishes
that version. The owner merges, unless the owner gives the merge to an agent
([CLAUDE.md](../CLAUDE.md#merges)). Nobody runs a release command by hand.

## Release a version

Open one pull request with these changes:

1. Set `version` in `release/manifest.json` to the next `vMAJOR.MINOR.PATCH`.
2. Add the notes as `docs/releases/<version>.md`.
3. Add the code changes of the release, if any.

The notes have this shape. `make release-check` validates it locally. In the
pull request checks, `make test-bootstrap` runs the same validation:

```markdown
# v1.2.0 — Release title

## Highlights

- User-facing changes.

## Compatibility and upgrade

Supported platforms, the upgrade boundary and the local-checkout entrypoint.
```

The first heading is the release title. The release body is the text from
`## Highlights` to the end. Do not claim that a native, owner-host or visual
check passed when it did not run.

Merge the release as the squash merge of one pull request into `main`.

## Update a manual pin

A person updates these pins with upstream provenance and runtime proof.
Renovate shows new releases of the pins that it tracks as notices, but cannot
compute their checksums.

- the archive, component and wheel checksums in `installer/archive-pins.json`
  that the daily pin workflow does not cover (see
  [archive pin proposals](security/supply-chain.md#archive-pin-proposals))
- the VS Code DEB in `installer/linux-code-pins.json`
- the Tailscale DEB in `installer/linux-package-pins.json`
- the Build Tools and VC++ runtime bootstrappers in
  `installer/buildtools-pin.json` and `installer/vcredist-pin.json`
- the Neovim plugin lock in `nvim/lazy-lock.json`
- the bootstrap Go toolchain in `installer/bootstrap-toolchain.tsv`
- the Homebrew install script commit in `installer/homebrew_bootstrap.go`
- the Gitleaks pin in `release.yml`
- the Mason registry snapshot, with `scripts/update-mason-registry.py` (see
  [its README](../nvim/mason-registry/README.md))

When the Starship pin changes, replace `tests/starship/config-schema.json` with
`.github/config-schema.json` of the same Starship release.

## Recover a failed release

- The release needs a successful first attempt of `installer-engine.yml` at
  the release commit. When the run on `main` is missing, failed, cancelled or
  rerun, the workflow uses a run on the tag, or starts one.
- Re-run the failed run of the release workflow. It keeps the tag, the draft
  and a valid native run.
- Never move or delete a release tag.
- After the merge, the release uses Gitleaks to scan each commit since the
  previous release. No pull request check runs this scan. For a reviewed false
  positive, add the exact finding (`commit:file:rule:line`) to
  `.gitleaksignore`, never a pattern or a path. Give the reason in the commit
  message. A quote of the flagged line in another file is a new finding. A
  re-run uses the `.gitleaksignore` of the failed release commit, so that
  version cannot pass.
- When a version cannot pass, merge the fix with a newer version. The old
  version gets no release.
- The workflow runs one release at a time, and GitHub keeps only the newest
  waiting run. A version that merged in between gets no release.
- If a draft has a `release-proof.json` that differs from the new proof,
  delete the draft and re-run.
- If immutable releases are off, the workflow publishes a mutable release and
  fails. Delete that release, turn on immutable releases and re-run.
- GitHub can refuse the tag push when the tagged commit changes a workflow
  file. No tag and no release exist then. Release that change with a later
  version change that does not touch a workflow.
