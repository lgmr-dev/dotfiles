# Installer

The Go installer behind `setup.sh` and `setup.ps1`. The
[README](../README.md) describes what it does for the user. The rules that the
code must keep and the test commands are in [AGENTS.md](../AGENTS.md).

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

DOTFILES_TEST_NATIVE_INVENTORY=1 go -C installer test -v -count=1 -run '^TestNativeBrewInventoryReadOnly$' ./...
```

On Windows, run the archive group only on a disposable account.

A test diagnostic must not print `tailscale status --json` or the full Windows
Terminal settings file. Both can contain account or personal data.

Hosted Ubuntu runners make `/usr/share` writable by all users and relax the
AppArmor limit on user namespaces. `scripts/prepare-disposable-linux-host.sh`
puts back the stock Ubuntu values before the desktop tests.

In `installer-engine.yml`, the step "Time the first containers after the image
pull" must run before the Build Tools lifecycle. The first container after a
pull is slow, and it caused the Build Tools timeouts of 2026-10-23.

The step "Move Claude Code from the archive of release v2.3.0 to its channel"
must run after the public keyboard journey and before the other installer
fixtures. The keyboard journey needs an absent installer state. Windows shares
its known folders between the steps, and v2.3.0 cannot read the records of later
releases.

## Mac suites

GitHub often has no free Mac. A job without a runner waits for 15 to 60 minutes,
and then GitHub cancels it. So `installer-engine.yml` starts five equal Mac lanes. A lane that
gets a Mac takes the next open suite of `.github/mac-suites.json` until none is
open. One Mac can prove all suites. `scripts/mac-pool.py` selects the suites,
gives them to the lanes and decides the result:

| Result | Pull request | `main`, daily run and release tag |
|---|---|---|
| Each selected suite passed | Pass | Pass |
| A suite failed, or a lane stopped after it got a Mac | Fail | Fail |
| No Mac ran a suite | Pass with a warning | Fail, after three waves of lanes |

On a pull request, a lane takes no new suite later than 20 minutes after the
start of the run, also when a Mac comes later. The gate waits for a suite that a
Mac runs. A rerun does not hide an earlier fault: a failed suite stays red until
a Mac proves it, and a failed setup of a lane until all selected suites pass.

To prove open suites before the merge, use "Re-run all jobs". "Re-run failed
jobs" keeps a green gate, so its lanes take no suite.

GitHub marks a run as failed when it drops a lane, also when `installer gate`
passed. Read the gate, not the result of the run. The release does the same.

On `main`, a wave starts when each lane of the wave before it ends. Thus a
result can take hours when GitHub has few Macs.

Each push to `main` runs the Mac suites of all changes since the last commit
with a successful `installer gate` on `main`. Thus a suite that is still open stays
selected until a Mac proves it. The suite `nvim-sync` runs only daily and for a
release tag. The suite `quality` holds the macOS part of `test.yml`, thus
`installer gate` decides about it, not `quality gate`.

The suites of one lane share a Mac, in the order of the workflow. `journey` is
first, because it needs an absent installer state. `missing-clt` and
`fresh-homebrew` are last, because they remove Xcode and Homebrew.

## External limits

Keep these limits of other tools when you change the file.

| File | Limit |
|---|---|
| `apple_clt_command.go` | macOS Bash 3.2 ignores `set -e` for a failed `[[ ]]`. Each test in the recipe needs `\|\| exit`. |
| `shell_profiles.go` | Bash 3.2 exits when `exec` fails in a startup file. The zsh handoff sets `execfail` for its `exec` only. |
| `installer/shells/zsh-core.zsh` | fzf-tab loads after `compinit` and before zsh-autosuggestions, and it binds Tab last. |
| `linux_keyboard_access.go` | The udev rule name must sort before `73-seat-late.rules`, where udev applies the seat access. |
| `linux_code.go` | `DEBCONF_DB_OVERRIDE` cannot hold a space, and dpkg runs scripts in `/`. The debconf file is an absolute path in `/var/tmp`. |
| `linux_code.go` | The answer `code/add-microsoft-repo=false` also stops the Code removal script from removing the Microsoft repository and key. |
| `lock_windows.go` | State publication uses `os.Root.Rename`. `os.Rename` cannot replace a file that a preview holds open. |
| `terminal/input_windows.go` | QuickEdit is off while setup reads keys. A mouse selection in QuickEdit stops the console. |
| `windows_buildtools_query_windows.go` | Call `QueryInformationJobObject` through `LazyProc.Call`. The `x/sys` wrapper lets Go move the output buffer. |
| `windows_buildtools_query_windows.go` | The Build Tools inspection limit is 2 minutes. A hosted inspection took 28.7 s, and a cold one took more than 30 s. |
| `tmux/plugins.sh` | Never run `continuum.tmux` or `handle_tmux_automatic_start.sh`. They can remove LaunchAgent or systemd start settings. |
| `tmux/tmux.conf` | Do not set `extended-keys-format`. tmux 3.4 on Ubuntu 24.04 rejects it, and tmux 3.5 uses CSI u already. |
| `ghostty/config` | Keep `window-save-state = default`. On macOS, `always` restores the old size after `maximize`. |
| `starship/starship.toml` | `command_timeout = 2000`. The 500 ms default stops Git LFS filters and prints "writing filter-process initialization failed". |
| `superfile/theme/` | superfile writes its own themes into this folder. The managed theme needs a name that superfile does not use. |
| `nvim/lua/plugins/lsp-config.lua` | Without `--logpath` and `--metapath`, LuaLS writes into its Mason folder, which must not change. |
| `installer/shells/powershell-core.ps1` | PSReadLine rejects the full `-Colors` table for one unknown key. Set each version-specific key in its own call. |
| `tests/nvim/run.ps1` | On Windows, the Plenary directory harness gives false failures with `$PSNativeCommandUseErrorActionPreference`. Run each spec alone. |
| `tests/bootstrap/posix_fixture.py` | On Windows, the system `bash.exe` starts WSL. The fixtures use Git Bash. |
