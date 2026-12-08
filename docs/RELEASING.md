# Releasing dotfiles

A merge that changes `version` in `release/manifest.json` publishes that
version through [release.yml](../.github/workflows/release.yml). Merge is an
owner action. Nobody runs a release command by hand.

## Release a version

Open one pull request with these changes:

1. Set `version` in `release/manifest.json` to the next `vMAJOR.MINOR.PATCH`.
2. Add the notes as `docs/releases/<version>.md`.
3. Add the code changes of the release, if any.

The notes have this shape. `make release-check` validates it, and the pull
request checks run it:

```markdown
# v1.2.0 — Release title

## Highlights

- User-facing changes.

## Compatibility and upgrade

Supported platforms, the upgrade boundary and the local-checkout entrypoint.
```

The H1 text is the release title. The release body is the text from
`## Highlights` to the end. Do not claim that a native, owner-host or visual
check passed when it did not run.

`scripts/release.py publish` runs the release and stops at the first failure.
It needs these conditions:

- The merge is the squash merge of one pull request into `main`.
- On the head of that pull request, each required check has exactly one
  successful GitHub Actions run. Each other check completed as success,
  neutral or skipped.
- The latest GitHub release is immutable and older than the new version.
- Gitleaks finds nothing from the previous release to the merge commit. Put a
  reviewed false positive in `.gitleaksignore` as its exact fingerprint
  (`commit:file:rule:line`) with the reason. Never add a pattern or a path
  rule.
- A first-attempt run of `installer-engine.yml` at the release commit passes.
  If the push run on `main` fails or GitHub cancels it, the workflow starts a
  run on the tag. The release then takes longer.

## Update a manual pin

Renovate shows new releases of these pins as notices, but cannot compute
their checksums. Update each one with upstream provenance and runtime proof:

- the archive, component and wheel checksums in `installer/archive-pins.json`
  that the daily pin workflow does not cover (see
  [archive pin proposals](security/supply-chain.md#archive-pin-proposals))
- the bootstrap Go toolchain
- the Gitleaks pin in `release.yml`
- the Mason registry snapshot, with `scripts/update-mason-registry.py` (see
  [its README](../nvim/mason-registry/README.md))

## Recover a failed release

- Re-run the failed run of the release workflow. It keeps the tag, the draft
  and a valid native run.
- Never move or delete a release tag.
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
