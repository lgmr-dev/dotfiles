# Installer

The Go installer behind `setup.sh` and `setup.ps1`. The
[README](../README.md) describes what it does for the user. The rules that the
code must keep and the test commands are in [CLAUDE.md](../CLAUDE.md).

## Native tests

Tests that install packages, fonts or GUI apps, or change known folders, skip
unless an opt-in variable is set. The variables start with `DOTFILES_TEST_` or
`DOTFILES_NATIVE_`. Most of these tests are named `TestNative*`.
`.github/workflows/installer-engine.yml` shows which job sets which variable.

Do not run the tests that change the host on a workstation. Some remove
packages from the runner to get a clean baseline.
`DOTFILES_TEST_NATIVE_PACKAGES=1` with `GITHUB_ACTIONS=true` is one example.

Two groups are safe to run on a development machine. Run them from the
repository root:

```bash
# Download, install and remove the pinned archives in temporary folders.
DOTFILES_TEST_ARCHIVES=1 go -C installer test -v -count=1 -run '^TestNativeArchive' ./...

# Read the Homebrew inventory without a change (macOS).
DOTFILES_TEST_NATIVE_INVENTORY=1 go -C installer test -v -count=1 -run '^TestNativeBrewInventoryReadOnly$' ./...
```

Native tests that run the installed `dotfiles` command build it with the
`sentinelfixedrelease` tag. That build installs the Sentinel floor release, not
the latest one, so the result does not change when Sentinel publishes.
