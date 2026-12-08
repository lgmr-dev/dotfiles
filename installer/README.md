# Installer

The Go installer behind `setup.sh` and `setup.ps1`. The
[README](../README.md) describes what it does for the user. The rules that the
code must keep and the test commands are in [CLAUDE.md](../CLAUDE.md).

## Native tests

Tests that install packages, fonts or GUI apps, or change known folders, skip
unless an opt-in variable is set. The variables start with `DOTFILES_TEST_` or
`DOTFILES_NATIVE_`.
`.github/workflows/installer-engine.yml` shows which job sets which variable.

Do not run the tests that change the host on a workstation.
`DOTFILES_TEST_NATIVE_PACKAGES=1` alone installs and removes packages. On Linux
it uses APT. On macOS it adds a fixture tap and installs and removes fixture
formulas and casks in your Homebrew. With `GITHUB_ACTIONS=true`, some tests also
remove packages from the runner to get a clean baseline.

Two groups are safe to run on a macOS or Linux development machine. The
archive group needs a working zsh and tmux. The inventory group runs only on
macOS. Run them from the repository root:

```bash
# Download, install and remove the pinned archives in temporary folders.
DOTFILES_TEST_ARCHIVES=1 go -C installer test -v -count=1 -run '^TestNativeArchive' ./...

# Read the Homebrew inventory without a change (macOS).
DOTFILES_TEST_NATIVE_INVENTORY=1 go -C installer test -v -count=1 -run '^TestNativeBrewInventoryReadOnly$' ./...
```

On Windows, run the archive group only on a disposable account.
