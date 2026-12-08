# Installer

The Go installer behind `setup.sh` and `setup.ps1`. The
[README](../README.md) describes what it does for the user. The rules that the
code must keep are in [CLAUDE.md](../CLAUDE.md#installer-invariants).

## Run the tests

```bash
make test-installer
```

The target runs `gofmt`, `go vet` and the race suite with the Go version in
`go.mod`.

## Native tests

Tests named `TestNative*` change the real machine: packages, fonts, known
folders or GUI apps. Each one skips unless an opt-in `DOTFILES_TEST_*`
variable is set. `.github/workflows/installer-engine.yml` shows which job sets
which variable.

Do not set these variables on a workstation. Some tests remove packages from
the runner to get a clean baseline. `DOTFILES_TEST_NATIVE_PACKAGES=1` with
`GITHUB_ACTIONS=true` is one example.

Two groups are safe to run on a development machine:

```bash
# Download, install and remove the pinned archives in temporary folders.
DOTFILES_TEST_ARCHIVES=1 go test -v -count=1 -run '^TestNativeArchive' ./...

# Read the Homebrew inventory without a change (macOS).
DOTFILES_TEST_NATIVE_INVENTORY=1 go test -v -count=1 -run '^TestNativeBrewInventoryReadOnly$' ./...
```

Native tests that run the installed `dotfiles` command build it with the
`sentinelfixedrelease` tag. That build installs the Sentinel floor release, not
the latest one, so the result does not change when Sentinel publishes.
