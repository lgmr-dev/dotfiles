# Dotfiles

A menu-driven installer for my tools and their shared Rose Pine configuration.
You pick tools. Setup installs what they need, links the configuration and
records what it owns, so that Update and removal change only those things.

## Supported platforms

- macOS on Apple Silicon.
- Ubuntu and Debian on amd64 and arm64.
- Windows 10, Windows Server 2016 or later, on amd64.

WSL uses the Ubuntu and Debian choices. The menu shows only the tools that your
platform supports.

## Install

Clone to a folder that you keep. The managed configuration links back to the
checkout. Run setup as your normal user, not with `sudo`. Setup asks for the
administrator password only when a change that you approved needs it.

```bash
git clone https://github.com/lgmr-dev/dotfiles.git ~/dotfiles
cd ~/dotfiles
./setup.sh
```

On Windows, in PowerShell:

```powershell
git clone https://github.com/lgmr-dev/dotfiles.git $HOME\dotfiles
Set-Location $HOME\dotfiles
.\setup.ps1
```

If Windows blocks the script, run `Set-ExecutionPolicy -Scope Process Bypass`
in that window and try again. Developer Mode is not necessary.

Setup shows the full plan before it changes anything. Open a new terminal after
a change to the shell integration. Each run writes a log to `logs/` in the state
folder, for example `~/.local/state/dotfiles/logs/`.

## Update

```bash
git pull --ff-only
./setup.sh
```

Then choose **Update tools**. Update installs the versions that this checkout
pins. It does not get the latest version of a tool. The one exception is
Sentinel: Update installs its latest release.

If you come from a release before v1.2.0, or from a checkout made before the
history rewrite of November 2026, read [the upgrade guide](docs/UPGRADING.md)
first.

After a checkout update that changes the Neovim pins, run **Update tools**
before you open Neovim. Until then, Lazy stops at startup and Mason disables
its tools.

## Remove

Untick a tool in **Choose tools**. Setup removes only what it installed and
what no other selected tool uses. It restores the configuration that it
replaced. Tools that were there before, personal data, histories and
credentials stay. The removal of an unused machine-wide dependency is a
separate checkbox in the review.

If a run stops, the menu offers **Resume interrupted operation**. Do not delete
the state folder to start again.

On Linux, setup refreshes the APT lists before it installs a package. If a
source fails with an error, run `sudo apt update` to find it, fix or disable
it, then resume.

## Steps that setup does not do

| Tool | What you do |
|---|---|
| AeroSpace | Turn it on in System Settings, Privacy & Security, Accessibility. |
| Tailscale | On macOS, run `sudo brew services start tailscale`. Then run `sudo tailscale up`. Stop the service before you remove Tailscale. |
| Mac keyboard shortcuts | Log out and log in again. |
| US International dead keys | Add the input source "English (US, intl., with dead keys)" in Settings, Keyboard. Then log out and log in. |
| GNOME workspaces | Run the [one-time GNOME setup](#one-time-gnome-setup). |
| Agent CLIs, `gh`, `glab`, `az` | Sign in. Setup never writes credentials. |
| T3 Code | Turn on a signed-in provider in Settings, Providers. |
| Atuin | Run `atuin import auto` one time to copy your shell history. |
| Git | Set your name and email. Setup does not. |

## Things that act differently

Auto-updates are off for the tools that setup pins: Claude Code
(`DISABLE_UPDATES=1`), Copilot CLI (`COPILOT_AUTO_UPDATE=false`), OpenCode
(`OPENCODE_DISABLE_AUTOUPDATE=1`), Kiro CLI (`app.disableAutoupdates`), T3 Code
on Linux, and VS Code (`update.mode` is `none`). Use **Update tools** instead.
The switches live in the managed shell environment, so a tool that starts from
another environment, such as an IDE, can still update itself. Check reports
it, and Update puts the pinned version back.

VS Code Settings Sync copies `update.mode` to your other machines. Exclude it
from sync if those machines must update on their own.

Stop the OpenCode background server with `opencode service stop` before Update
or removal. Quit T3 Code and Zen before setup changes or removes them.

Kiro CLI is not available on Windows, because Kiro ships it there only as an
MSI installer.

Setup never changes your login shell. The `zsh from bash terminals` option
starts zsh from an interactive bash, for accounts that cannot use `chsh`. Bash
functions and aliases do not carry over. Put zsh versions in `~/.zshrc.local`.

On macOS and Linux, Neovim becomes `EDITOR` and `VISUAL`. Edit root-owned files
with `sudo -e <file>`, not `sudo nvim`.

## Git privacy guard

The guard sets `user.useConfigOnly = true` and points `core.hooksPath` to
`git/hooks` in the checkout. In a clone with a remote, it stops a commit or a
push that has an address that is not public. It checks the author, committer,
tagger, message and ref name. Public addresses are the GitHub and GitLab noreply addresses,
the Anthropic and OpenAI noreply addresses, the GitHub web-flow committer and
the reserved example domains.

After its check, the guard runs the hook of the same name in `.git/hooks`. To
allow other addresses in one repository, run the command that the guard
prints.

`git lfs install` cannot write its hooks while the guard is on. Run this one
time in each LFS repository:

```sh
git -c core.hooksPath="$(git rev-parse --path-format=absolute --git-common-dir)/hooks" lfs install --local
```

`pre-commit install` does not work while `core.hooksPath` is set.

## Sentinel

[Sentinel](https://github.com/lgmr-dev/sentinel) installs shared rules and
skills for Codex, Claude Code, Copilot, Kiro and OpenCode. Setup installs it
for each agent that it finds.

**Sentinel without attribution** sets `sentinel.attribution = off` in the
managed Git config. Agents then name no model or tool in commits and pull
requests. To change one repository, run this in it:

```sh
git config sentinel.attribution on   # or off
```

Do not use `--global` for this key, because it can edit the managed block. To
remove Sentinel, untick both Sentinel boxes.

## Cheat sheets

`Ctrl+B`, then `w` means: press `Ctrl+B`, release, then press `w`. `Ctrl+B` is
the prefix in tmux and Herdr.

### Herdr

Start it with `herdr`. Herdr runs on macOS, Linux and Windows.

| Keys | Result |
|---|---|
| Prefix, `w` or `g` | Open the navigator. |
| Prefix, `p` or `n` | Previous or next tab. |
| Prefix, `1` to `9` | Go to a tab. |
| Prefix, `\|` or `v` | Split left and right. |
| Prefix, `-` | Split top and bottom. |
| Prefix, `d` or `q` | Detach. |
| Prefix, `,` | Rename the tab. |
| Prefix, `$` | Rename the workspace. |
| Prefix, Up or Down | Previous or next workspace. |
| Prefix, `Ctrl+Alt+1` to `9` | Go to a workspace. Alt is Option on macOS. |
| Prefix, `Shift+A` or `a` | Previous or next agent. |
| Prefix, `Ctrl+1` to `9` | Focus an agent. |

A named Herdr session is a separate server. Attach to it from a normal shell.

Config: `~/.config/herdr/config.toml`, or `%APPDATA%\herdr\config.toml` on
Windows.

### tmux (macOS and Linux)

Windows and panes count from 1. Sessions save every 15 minutes and restore at
start. The first start can say `Tmux resurrect file not found!`.

| Keys | Result |
|---|---|
| Prefix, `c` | New window. |
| Prefix, `1` to `9` | Go to a window. |
| Prefix, `n` or `p` | Next or previous window. |
| Prefix, `,` | Rename the window. |
| Prefix, `$` | Rename the session. |
| Prefix, `\|` | Split left and right. |
| Prefix, `-` | Split top and bottom. |
| Prefix, `h`, `j`, `k`, `l` | Focus a pane. |
| Prefix, `H` or `L` | Move the window left or right. |
| Prefix, `w` | Session, window and pane tree. |
| Prefix, `d` | Detach. |
| Prefix, `r` | Reload the config. |
| Prefix, `Ctrl+S` | Save the session. |
| Prefix, `Ctrl+R` | Restore the session. |

To copy: press prefix, `[`. Move with vi keys, press `v` to select and `y` to
copy to the system clipboard. Prefix, `]` pastes.

The Rose Pine variant is `main`. To change it live, use `main`, `moon` or
`dawn`:

```bash
tmux set -g @rosepine-variant moon
tmux source-file ~/.tmux.conf
```

### Navigation (macOS and Linux)

The same physical keys move between apps, windows and workspaces on both
systems. The keys use Mac labels. On Linux, they need the Mac keyboard
shortcuts option.

| Keys | macOS | Linux |
|---|---|---|
| `Cmd+Tab` | Switch apps | GNOME app switcher |
| ``Cmd+` `` | Next window of the app | Next window of the app |
| `Cmd+Space` | Spotlight | Activities search |
| `Ctrl+Up` | Mission Control | Activities overview |
| `Ctrl+Down` | Windows of the app | Windows of all apps |
| `Ctrl+Left` or `Ctrl+Right` | Previous or next Space | Previous or next workspace |
| `Cmd+H`, `Cmd+M` | Hide, minimize | Hide the window |
| `Ctrl+Cmd+Q` | Lock the screen | Lock the screen |
| `Option+1` to `9` | Go to an AeroSpace workspace | Go to a workspace (after the GNOME setup) |
| `Option+Shift+1` to `9` | Send the window to a workspace | Send the window to a workspace (after the GNOME setup) |
| `Option+Tab` | Previous workspace | Previous window |
| `Ctrl+Option+L` or `H` | Focus the window right or left | Next or previous window |

GNOME does not tile windows.

#### One-time GNOME setup

These commands give GNOME nine fixed workspaces and move `Super+1` to `9`
(your `Option+1` to `9`) from the dock to the workspaces. Setup never runs
them.

```sh
gsettings set org.gnome.mutter dynamic-workspaces false
gsettings set org.gnome.desktop.wm.preferences num-workspaces 9
gsettings set org.gnome.shell.extensions.dash-to-dock hot-keys false
for i in {1..9}; do gsettings set org.gnome.shell.keybindings switch-to-application-$i "[]"; done
for i in {1..9}; do gsettings set org.gnome.desktop.wm.keybindings switch-to-workspace-$i "['<Super>$i']"; done
for i in {1..9}; do gsettings set org.gnome.desktop.wm.keybindings move-to-workspace-$i "['<Super><Shift>$i']"; done
```

To undo them:

```sh
gsettings reset org.gnome.mutter dynamic-workspaces
gsettings reset org.gnome.desktop.wm.preferences num-workspaces
gsettings reset org.gnome.shell.extensions.dash-to-dock hot-keys
for i in {1..9}; do gsettings reset org.gnome.shell.keybindings switch-to-application-$i; done
for i in {1..9}; do gsettings reset org.gnome.desktop.wm.keybindings switch-to-workspace-$i; done
for i in {1..9}; do gsettings reset org.gnome.desktop.wm.keybindings move-to-workspace-$i; done
```

### AeroSpace (macOS)

AeroSpace tiles each window and gives you nine workspaces. It starts at login
and reloads its config when the file changes.

| Keys | Result |
|---|---|
| `Option+1` to `9` | Go to a workspace. |
| `Option+Shift+1` to `9` | Send the window to a workspace. |
| `Option+Tab` | Previous workspace. |
| `Ctrl+Option+H`, `J`, `K`, `L` | Focus a window. |
| `Ctrl+Option+Shift+H`, `J`, `K`, `L` | Move a window. |
| `Ctrl+Option+-` or `=` | Shrink or grow the window. |
| `Ctrl+Option+/` | Tiles. Press again to change the direction. |
| `Ctrl+Option+,` | Stacked windows. Press again to change the direction. |
| `Ctrl+Option+F` | Full screen. |
| `Ctrl+Option+Shift+;` | Service mode: `Esc` reloads, `r` resets the layout, `f` floats the window, Backspace closes the other windows. |

Do not use the green full-screen button. It moves the window to a macOS Space
that AeroSpace does not manage.

To send an app to a fixed workspace each time it opens, find its ID with
`aerospace list-apps` and add this to `aerospace/aerospace.toml`:

```toml
[[on-window-detected]]
if.app-id = 'com.mitchellh.ghostty'
run = 'move-node-to-workspace 1'
```

### Mac keyboard shortcuts (Linux)

For a Mac keyboard on Linux. Linux sees Cmd as Alt and Option as Super. The
xremap remapper makes the keys act as they do on macOS. Setup adds one udev
rule that lets the user at the screen, not an SSH session, read keyboards. As
with any key remapper, your own programs can then read keystrokes.

| Keys (Mac labels) | Result |
|---|---|
| `Cmd+C`, `V`, `X`, `Z`, `A`, `S`, `F`, `T`, `W`, `Q`, `Cmd+Shift+Z`, `Cmd+Shift+T`, `Cmd+click` | The usual app action. |
| In a terminal: `Cmd+C`, `V`, `T`, `N`, `W`, `Q`, `K`, `1` to `9`, `Cmd+Shift+W` | Copy, paste, new tab, new window, close tab, quit, clear, go to tab, close window. Other `Cmd` keys do nothing, so `Ctrl+C`, `Ctrl+Z` and `Ctrl+D` stay distinct. |
| In Ghostty: `Cmd+D`, `Cmd+Shift+D` | Split right, split down. |
| In Ghostty: `Cmd+W`, `Cmd+Option+W` | Close the split, close the tab. |
| In Ghostty: `Cmd+[`, `Cmd+]` | Previous or next split. |
| In Ghostty: `Cmd+Option+arrow`, `Cmd+Ctrl+arrow` | Go to the split, resize the split. |
| In Ghostty: `Cmd+Up`, `Cmd+Down` | Previous or next prompt. |
| In Ghostty: `Cmd+Home`, `End`, `PageUp`, `PageDown`, `Cmd+Enter` | Scroll, full screen. |
| `Cmd+Option+Up`, `Down`, `Left`, `Right`, `Cmd+Shift+[`, `]` | Previous or next tab. |
| In a browser: `Cmd+[`, `Cmd+]` | Back, forward. |
| `Cmd+Left`, `Right`, `Up`, `Down` | Line start or end, document start or end. Add `Shift` to select. |
| `Option+Left`, `Right`, `Option+Backspace` | Previous or next word, delete the word. |
| `Cmd+Backspace` | Delete to the line start. In a file manager, move to the trash. |
| `Cmd+Shift+3`, `4`, `5` | Screenshot, screenshot tool. |
| `Ctrl+Cmd+F` | Full screen. |
| `Ctrl+Cmd+Space` | Emoji picker. |
| `Cmd+Option+Esc` | Open Resources or System Monitor. |
| In a browser, Obsidian, Slack, Discord, Signal, Thunderbird or LibreOffice: `Ctrl+A`, `E`, `K`, `D`, `H`, `F`, `B`, `N`, `P` | The Mac text keys. |
| In a browser: `Cmd+Option+I` | Developer tools. |
| In a file manager: `Cmd+Up`, `Down`, `[`, `]`, `Cmd+Shift+.`, `Cmd+Shift+G`, `Cmd+Option+Backspace` | Parent folder, open, back, forward, hidden files, go to folder, delete. |

GNOME shortcuts that have no Mac meaning, such as `Option+F4`, do nothing.
`Ctrl` keeps its Linux meaning outside the text keys, and code editors keep
Linux `Ctrl`. In terminals, `Option` is `Alt`, so fzf `Alt+C` and Neovim
`Alt+h`, `j`, `k`, `l` work. Right Alt (AltGr) does not change.

In a GNOME Wayland session, the app rules need the xremap GNOME Shell
extension, which setup does not install.

Config: `~/.config/xremap/config.yml`, a link to `xremap/config.yml`. It
reloads after an edit.

### US International dead keys (Linux)

The Linux "English (US, intl., with dead keys)" layout puts accents on more
letters than Windows does. For example, `'` then `s` types `ś`. This option
makes `'`, `"`, `^`, `` ` `` and `~` act as they do on Windows.

| Keys | Result |
|---|---|
| `'` then `a`, `e`, `i`, `o`, `u`, `y`, `c` | `á`, `é`, `í`, `ó`, `ú`, `ý`, `ç` |
| `"` then `a`, `e`, `i`, `o`, `u`, `y` | `ä`, `ë`, `ï`, `ö`, `ü`, `ÿ` |
| `^` then `a`, `e`, `i`, `o`, `u` | `â`, `ê`, `î`, `ô`, `û` |
| `` ` `` then `a`, `e`, `i`, `o`, `u` | `à`, `è`, `ì`, `ò`, `ù` |
| `~` then `a`, `o`, `n` | `ã`, `õ`, `ñ` |
| The accent, then Space | The accent symbol. |
| The accent, then another key | The symbol, then the key. |
| AltGr with the accent key | The symbol at once. |

`"` then `Y` types `"Y`, as on Windows. In IBus, `^`, `` ` `` or `~` two times
types the symbol only one time. Use AltGr for these symbols, for example
AltGr+`` ` `` three times for a Markdown code fence.

Config: `~/.XCompose`, a link to `xcompose/XCompose`. If you have
`~/.config/ibus/Compose`, `~/.config/gtk-4.0/Compose` or
`~/.config/gtk-3.0/Compose`, its rules apply instead.

### Neovim

The leader is Space. Press `<leader>?` to see the keys of the current buffer.

| Keys | Result |
|---|---|
| `Ctrl+P` | Find a file. |
| `<leader>fg` | Search text in the project. |
| `<leader>fb` | Open buffers. |
| `<leader>fd` | Diagnostics. |
| `Alt+h`, `j`, `k`, `l` | Focus a window. |
| `gd`, `gr` | Definition, references. |
| `K` | Documentation. |
| `<leader>rn` | Rename. |
| `<leader>ca` | Code actions. |
| `[d`, `]d` | Previous or next diagnostic. |
| `[h`, `]h` | Previous or next Git hunk. |
| `<leader>gp` | Preview the hunk. |
| `<leader>gt` | Toggle line blame. |
| `<leader>gf` | Format. |
| `:wnf` | Save one time without a format. |
| `<leader>u` | Undo tree. |
| `<leader>mr` | Toggle rendered Markdown. |
| `<leader>lt` | Toggle relative line numbers. |
| `gcc` | Toggle a comment. |
| `<leader>b` | Toggle a breakpoint. |
| `F5`, `F10`, `F11`, `F12` | Continue, step over, step into, step out. |

`:w` formats the file, with a 10-second limit. If a save fails, `:ConformInfo`
shows the formatter.

Config: `~/.config/nvim`, or `%LOCALAPPDATA%\nvim` on Windows. Both point to
`nvim/`.

### Shell

zsh on macOS and Linux and PowerShell 7 on Windows share these keys:

| Keys | Result |
|---|---|
| Tab | Completion menu. |
| Up, Down | History search with the typed prefix. |
| `Ctrl+R` | History search with fzf, or Atuin when you select it. |
| `Ctrl+T` | Insert a file path. |
| `Alt+C` | Change to a folder. |
| `Esc` | vi normal mode. |
| `z <name>` | Go to a folder that you used before. |
| `zi` | Pick a known folder. |
| `spf` | superfile file manager. |

In zsh, `Cmd+Left`, `Cmd+Right`, `Option+Left`, `Option+Right`,
`Cmd+Backspace` and `Option+Backspace` move and delete as on macOS. `ls`, `l`,
`la`, `lla` and `lt` use `lsd`.

Put zsh changes in `~/.zshrc.local` and login settings in `~/.zprofile.local`.
Setup does not change these files. The managed folders come first on `PATH`.
To override one, add the entry below the managed block, or in
`~/.zshrc.local`.

Atuin keeps history on the machine. It syncs only to
`http://127.0.0.1:8888`, where no server runs unless you start
`atuin-server`.

For lazydocker with Podman on Linux, run
`systemctl --user enable --now podman.socket` one time and set
`DOCKER_HOST="unix://$XDG_RUNTIME_DIR/podman/podman.sock"`.

In gh-dash, `M` runs `gh pr merge --admin`, which bypasses the rules that let
your account bypass them.

### Starship git status

| Symbol | Meaning |
|---|---|
| `✓` | Clean |
| `?(n)` | Untracked files |
| `!(n)` | Changed files |
| `++(n)` | Staged files |
| `✘(n)` | Deleted files |
| `⇡(n)`, `⇣(n)` | Commits ahead, behind |
| `$` | A stash exists |

### Clipboard

Neovim and tmux copy to the system clipboard with the first tool that works:

| Environment | Tool |
|---|---|
| macOS | `pbcopy` |
| Linux Wayland | `wl-copy` |
| Linux X11 | `xclip`, then `xsel` |
| Windows or a WSL bridge | `win32yank.exe` |
| tmux without a display | OSC 52 |
| Neovim over SSH | OSC 52 to copy. `p` pastes the last Neovim copy. Use the terminal key to paste the local clipboard. |

OSC 52 needs a terminal that allows it.

## Development

Run `make hooks` one time in each clone. Then run the local gate before a pull
request:

```bash
make ci
```

On Windows, run `.\test.ps1`. [CLAUDE.md](CLAUDE.md) lists the commands and the
rules for changes. [docs/RELEASING.md](docs/RELEASING.md) describes a release.
Report a vulnerability as [SECURITY.md](SECURITY.md) describes.

## License

See [LICENSE](LICENSE). Pinned tools, the Mason registry snapshot and the Rose
Pine Moon theme for T3 keep their own licenses in [LICENSES](LICENSES).
