# Dotfiles

A menu-driven installer for my tools and their shared Rose Pine configuration.
You pick tools. Setup installs what they need, links the configuration and
records what it owns, so that Update and removal change only those things.

## Supported platforms

- macOS on Apple Silicon.
- Ubuntu and Debian on amd64 and arm64.
- Windows on amd64.

WSL uses the Ubuntu and Debian choices. The menu shows only the tools that your
platform supports. CI runs the native install tests on macOS 26, Ubuntu 26.04,
Debian 13 and Windows Server 2025.

## Install

Clone to a folder that you keep. On macOS and Linux, most managed
configuration files are links to the checkout. On Windows, setup copies them,
and Neovim uses a junction to the checkout. Do not move or delete the
checkout.

Run setup as your normal user, not with `sudo` or as administrator. When a
change that you approved needs administrator rights, setup can ask for the
`sudo` password on macOS and Linux. On Windows, setup asks Windows to elevate
the vendor installer, and Windows shows its elevation prompt.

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

Setup asks for a confirmation before it installs, updates or removes tools or
configuration. Press `d` on the confirmation screen to see the full plan. Open a
new terminal after a change to the shell integration. Each apply writes a log to
`logs/` in the state folder, for example `~/.local/state/dotfiles/logs/`.

## Update

If you come from a release before v1.2.0, or from a checkout made before the
history rewrite of November 2026, follow [the upgrade guide](docs/UPGRADING.md)
instead.

1. Open setup in your current checkout. Finish the interrupted operation, if
   there is one, as [If a run stops](#if-a-run-stops) says. Resume needs the
   checkout that started the operation.
2. Commit or save your local changes in the checkout.
3. On a branch, pull with `git pull --ff-only`. On a tag, run `git fetch
   --tags` and check out the target tag.
4. Open setup again and choose **Update tools**.

Update installs the versions that this checkout pins, with these exceptions:

- Sentinel gets its latest release.
- Claude Code, Codex, Copilot, OpenCode and Pi get their latest npm release. On
  macOS, the Homebrew ones get the latest release in the local Homebrew
  metadata, because setup does not run `brew update`. Update never moves a
  healthy CLI back to an earlier version.
- Kiro CLI, VS Code on macOS and Zen on Linux update themselves. Update does
  not replace a copy that the vendor updated, and Check keeps it as owned, with
  a note. An exception is a copy that lacks a command of the reviewed pin, or a
  Zen copy with the first profile wrapper. Setup then installs the reviewed pin
  and keeps the folder of the vendor update.
- On Linux, Update keeps an owned VS Code that is newer than the pin. Repair
  installs the pin again when Code fails its check.

On a machine where the agent CLIs came from archives, the first Update
installs them from npm or Homebrew and removes the archive folders from `PATH`.
The next **Choose tools** apply removes the archive copies.

After a checkout update that changes the Neovim pins, run **Update tools**
before you open Neovim. Until then, Lazy stops at startup and Mason disables
its tools.

## Remove

Untick a tool in **Choose tools**. Setup removes a resource only when these
conditions are true:

- Setup installed it.
- Its recorded identity still matches. For most resources, this means that you
  did not change it.
- Setup finds no other tool that uses it.

Zen on macOS and T3 Code on macOS and Windows update themselves, so setup does
not compare their bytes:

- On macOS, setup checks the developer signature at the recorded path. If you
  install the app again from the same developer, setup removes that copy.
- On Windows, setup runs the signed T3 Code uninstaller. It cannot tell an edit
  of the unsigned app files from an app update, so it removes the app also
  after such an edit.

When you did not change a managed configuration, setup restores the
configuration that it replaced. Tools that were there before stay. Personal
data, histories and credentials stay. A shared or machine-wide dependency goes
only when you tick its checkbox in the review, because setup cannot see each
outside use.

## If a run stops

Open setup again and choose **Resume interrupted operation**. If setup offers
**Restore interrupted files** in place of Resume, choose it. It puts back the
earlier files and cancels the operation. Then make the change again. Do not
delete the state folder to start again. If you already updated the checkout,
follow [Resume an interrupted
operation](docs/UPGRADING.md#resume-an-interrupted-operation).

## Steps that setup does not do

| Tool | What you do |
|---|---|
| AeroSpace | Turn it on in System Settings, Privacy & Security, Accessibility. |
| Tailscale on Linux | Run `sudo tailscale up`. |
| Tailscale on macOS | Run `sudo brew services start tailscale`, then `sudo tailscale up`. Stop the service before you remove Tailscale. Setup installs the CLI and the daemon, not the menu-bar app. |
| Mac keyboard shortcuts | Log out and log in again. |
| US International dead keys | Add the input source "English (US, intl., with dead keys)" in Settings, Keyboard. Then log out and log in. |
| GNOME workspaces | Run the [one-time GNOME setup](#one-time-gnome-setup). |
| Agent CLIs, `gh`, `glab`, `az` | Sign in. Setup never writes credentials. |
| T3 Code | Turn on a signed-in provider in Settings, Providers. |
| Atuin | Run `atuin import auto` one time to copy your shell history. |
| OpenWhispr | Choose the microphone and the model. On Wayland, auto-paste also needs `ydotool`, its `ydotoold` daemon and access to input devices. Setup does not give that access. |
| Git | Set your name and email. Setup does not. |

T3 Code can also install its own Codex runtime with **Connect with ChatGPT**.
That runtime does not need a separate Codex CLI. See the
[T3 provider setup](https://github.com/pingdotgg/t3code/blob/81493efb71e8e8244f95d3e9f71d8369654ab151/docs/user/install.md#providers).

Homebrew changes the owner of the Tailscale formula paths when it starts the
root service. If a removal then fails on those paths, keep the error output.
Remove only the paths that the Homebrew warning lists, as the warning tells you.
Then retry the removal in setup. Do not change the owner of the whole prefix.

## Behavior that setup changes

On Linux, the start script of T3 Code turns off its auto-updates. Use **Update
tools** for it. The agent CLIs keep their own updaters on and come from the
standard channel of their vendor:

| CLI | macOS | Linux and Windows |
|---|---|---|
| Claude Code | Homebrew cask `claude-code` | npm `@anthropic-ai/claude-code` |
| Codex | Homebrew cask `codex` | npm `@openai/codex` |
| GitHub Copilot | Homebrew cask `copilot-cli` | npm `@github/copilot` |
| OpenCode | Homebrew formula `opencode` | npm `@opencode/cli` |
| Pi | npm `@earendil-works/pi-coding-agent` | npm `@earendil-works/pi-coding-agent` |

npm uses the managed Node.js and one private prefix, `<state>/npm-global`.
`<state>` is `~/.local/state/dotfiles` on macOS and Linux, and
`%LOCALAPPDATA%\dotfiles` on Windows. The managed shell puts its commands on
`PATH` and sets `NPM_CONFIG_PREFIX` to it. Your own `npm install -g` in that
shell also goes there, and the variable overrides a `prefix` in `~/.npmrc`.
nvm does not accept the variable. To use nvm or your own prefix, unset it in a
local hook. When you remove the last npm CLI, the folder leaves `PATH`, and your
own packages stay in it.

npm runs the install scripts of these CLIs and of their dependencies, also with
a personal `ignore-scripts=true`. A copy that you installed outside the private
prefix stays yours. On macOS, a command of another source at the Homebrew bin
path blocks the cask install until you remove it. To remove a cask, also tick
the machine-wide removal choice.

Setup sets `app.disableAutoupdates` to `false` in the Kiro `settings/cli.json`.
An existing `true` needs your approval in the review. After a vendor update of
Kiro CLI or Zen on Linux, removal deletes the command link and keeps the
updated copy. Delete that folder yourself.

Setup sets the VS Code `update.mode` to `default`. Settings Sync copies it to
your other machines. Exclude it from sync if those machines must not update.
On Linux, setup does not add the Microsoft APT repository, because the Code
package removes that repository only on purge.

Setup writes these T3 Code settings to `userdata/settings.json` in the default
T3 home, `~/.t3`. A T3 server whose `T3CODE_HOME` names another home does not
read them.

| Setting | Value |
|---|---|
| New threads | Start in a new worktree, with a semantic branch name |
| Worktrees | Clean up eligible worktrees after a PR merge or a thread deletion |
| Merge method | Squash, with agent credits removed |
| Provider update checks | On, the T3 default. Repair turns them on again. |
| Threads | Resume after usage limits, no auto-settle, compaction on return |
| Theme | Rosé Pine Moon |

The provider **Update** and **Update all** buttons in T3 Code run the updaters
of the agent CLIs. Check keeps the updated CLIs as owned.

Only one T3 server can use a T3 home at a time. If the app shows "This T3 home
is unavailable", stop the other `t3` server. `t3 service uninstall` removes the
T3 background service. To get the `t3` command from the desktop app, see
[the t3 command](https://github.com/pingdotgg/t3code/blob/81493efb71e8e8244f95d3e9f71d8369654ab151/docs/user/install.md#the-t3-command).

T3 Code copies its V1 history into a V2 database one time, at the first V2
start. Before that start, stop T3 and back up the `userdata` folder of the T3
home that your server uses. See the
[T3 migration guide](https://github.com/pingdotgg/t3code/blob/81493efb71e8e8244f95d3e9f71d8369654ab151/docs/user/thread-migration.md).

Stop the OpenCode background server with `opencode service stop` before Update
or removal. Quit T3 Code and Zen before setup changes or removes them.

After an Update of `gh`, a Git credential helper line that an older `gh` wrote
can point to a removed version. Open a new terminal and run
`gh auth setup-git`.

Kiro CLI is not available on Windows, because Kiro ships it there only as an
MSI installer.

Setup never changes your login shell. The **zsh from bash terminals** option
starts zsh from an interactive bash, for accounts that cannot use `chsh`. Bash
functions and aliases do not carry over. Put zsh versions in `~/.zshrc.local`.

The **Git** selection sets `pull.rebase = true` and `fetch.prune = true`. Your
own values in `~/.gitconfig`, or below the managed lines in `git/config` in
`$XDG_CONFIG_HOME` (by default `~/.config`), take precedence.

On macOS and Linux, the **Neovim** selection makes Neovim `EDITOR` and `VISUAL`.
Edit root-owned files with `sudo -e <file>`, not `sudo nvim`. `sudo -e` ignores
`PATH`, so setup sets `SUDO_EDITOR` to the full Neovim path. When that path has
a space, a tab or a backslash, setup does not set it.

On Linux, Obsidian starts with `--no-sandbox`. Ubuntu blocks the Chromium
sandbox of an app that no AppArmor profile names.

The Atuin configuration syncs only to `127.0.0.1` and turns off `atuin ai`.
Your history does not go to the Atuin servers.

## Git privacy guard

The guard sets `user.useConfigOnly = true` and points `core.hooksPath` to
`git/hooks` in the checkout.

In a clone with a remote, the guard stops a commit when the author or
committer address is not on its allowlist. It also stops a commit when the
name field contains such an address. Before a push, it checks each new commit
and tag: the author, committer, tagger, signature, message and ref name.

The allowlist has the GitHub and GitLab noreply addresses, `noreply`,
`support` and `web-flow` at `github.com`, the Anthropic and OpenAI noreply
addresses and the reserved example domains. A real work address fails, also
when it is public. `git/hooks/guard` has the exact patterns.

After its check, the guard runs the hook of the same name in the `hooks`
folder of the repository. Git does not run the `reference-transaction`,
`post-index-change`, `fsmonitor-watchman`, `push-to-checkout` and `p4-*`
hooks of a repository while the guard is on.

To turn the guard off in one repository, run the command that the guard
prints. It points `core.hooksPath` to the `hooks` folder of that repository. A
repository that sets its own `core.hooksPath`, for example with `make hooks`,
also does not use the guard.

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

Config: `~/.config/herdr/config.toml`, or `$XDG_CONFIG_HOME/herdr/config.toml`
when `XDG_CONFIG_HOME` is set. On Windows: `%APPDATA%\herdr\config.toml`.

### tmux (macOS and Linux)

tmux windows and panes count from 1. Sessions save every 15 minutes and restore
at start. The first start can say `Tmux resurrect file not found!`.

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
| Prefix, `Ctrl+S` | Save the session layout. |
| Prefix, `Ctrl+R` | Restore the session layout. |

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
| `Ctrl+Option+L` or `Ctrl+Option+H` | Focus the window right or left | Next or previous window |

On macOS, ``Ctrl+Option+` `` opens and closes the
Ghostty quick terminal from any app.

#### One-time GNOME setup

These commands give GNOME nine fixed workspaces and move `Super+1` to `9`
(your `Option+1` to `9`) from the dock to the workspaces. Setup never runs
them.

```bash
gsettings set org.gnome.mutter dynamic-workspaces false
gsettings set org.gnome.desktop.wm.preferences num-workspaces 9
gsettings set org.gnome.shell.extensions.dash-to-dock hot-keys false
for i in {1..9}; do gsettings set org.gnome.shell.keybindings switch-to-application-$i "[]"; done
for i in {1..9}; do gsettings set org.gnome.desktop.wm.keybindings switch-to-workspace-$i "['<Super>$i']"; done
for i in {1..9}; do gsettings set org.gnome.desktop.wm.keybindings move-to-workspace-$i "['<Super><Shift>$i']"; done
```

To restore the GNOME defaults:

```bash
gsettings reset org.gnome.mutter dynamic-workspaces
gsettings reset org.gnome.desktop.wm.preferences num-workspaces
gsettings reset org.gnome.shell.extensions.dash-to-dock hot-keys
for i in {1..9}; do gsettings reset org.gnome.shell.keybindings switch-to-application-$i; done
for i in {1..9}; do gsettings reset org.gnome.desktop.wm.keybindings switch-to-workspace-$i; done
for i in {1..9}; do gsettings reset org.gnome.desktop.wm.keybindings move-to-workspace-$i; done
```

### AeroSpace (macOS)

AeroSpace tiles ordinary windows and gives you nine workspaces. Dialogs and
some small windows float. It starts at login and reloads its config when the
file changes. It parks the windows of other workspaces in a corner of the
screen, so Mission Control shows them small in that corner.

The workspace keys are in [Navigation](#navigation-macos-and-linux).

| Keys | Result |
|---|---|
| `Ctrl+Option+H`, `Ctrl+Option+J`, `Ctrl+Option+K`, `Ctrl+Option+L` | Focus a window. |
| `Ctrl+Option+Shift+H`, `Ctrl+Option+Shift+J`, `Ctrl+Option+Shift+K`, `Ctrl+Option+Shift+L` | Move a window. |
| `Ctrl+Option+-` or `Ctrl+Option+=` | Shrink or grow the window. |
| `Ctrl+Option+/` | Tiles. Press again to change the direction. |
| `Ctrl+Option+,` | Stacked windows. Press again to change the direction. |
| `Ctrl+Option+F` | Full screen. |
| `Ctrl+Option+Shift+;` | Service mode: `Esc` reloads, `r` resets the layout, `f` switches the window between floating and tiling, Backspace closes the other windows, `Ctrl+Option+Shift+H`, `J`, `K` or `L` joins the window with its neighbor in that direction. A neighbor container takes the window. A neighbor window gets a new container with it. |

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

Linux sees Cmd as Alt and Option as Super. The xremap remapper makes the keys
act as they do on macOS. In a GNOME Wayland session, xremap needs its GNOME
Shell extension to identify a window, and setup does not install it. Without it,
the keys stay unchanged.

Setup adds one udev rule that gives keyboard access to the account that is
logged in at the screen. Each program of that account can then read keystrokes,
also a program from an SSH login.

The keys outside a terminal:

| Keys (Mac labels) | Result |
|---|---|
| `Cmd` with a letter other than `H` and `M`, `Cmd+Shift+Z`, `Cmd+Shift+T`, `Cmd+click` | The same key with `Ctrl`, so `Cmd+C` copies. The app decides what that key does. |
| `Cmd+Left`, `Cmd+Right` | Line start, line end. Add `Shift` to select. |
| `Cmd+Up`, `Cmd+Down` | Document start, document end. Add `Shift` to select. In a file manager, parent folder and open. |
| `Option+Left`, `Option+Right` | Previous word, next word. |
| `Option+Backspace` | Delete the word. |
| `Cmd+Backspace` | Delete to the line start. In a file manager, move to the trash. |
| `Cmd+Option+Left`, `Cmd+Option+Right` | Previous tab, next tab. `Cmd+Option+Up`, `Cmd+Option+Down`, `Cmd+Shift+[` and `Cmd+Shift+]` also work. |
| `Cmd+Shift+3` | Screenshot of the screen. |
| `Cmd+Shift+4`, `Cmd+Shift+5` | Screenshot tool. |
| `Ctrl+Cmd+F` | Full screen. |
| `Ctrl+Cmd+Space` | Emoji picker. |
| `Cmd+Option+Esc` | Open Resources or System Monitor. |

In a terminal, the [navigation](#navigation-macos-and-linux) keys, the
screenshot keys, `Ctrl+Cmd+F` and `Ctrl+Cmd+Space` still work. Another `Cmd` key
without a terminal action does nothing, so `Ctrl+C`, `Ctrl+Z` and `Ctrl+D` stay
distinct. The common terminal shortcuts:

| Keys | Result |
|---|---|
| `Cmd+Left`, `Cmd+Right` | Line start, line end. `Shift` does not select. |
| `Cmd+Backspace` | Delete to the line start. |
| `Cmd+C`, `Cmd+V` | Copy, paste. |
| `Cmd+A`, `Cmd+F` | Select all, search. |
| `Cmd+T`, `Cmd+N` | New tab, new window. |
| `Cmd+W` | Close the tab. In Ghostty, close the split. |
| `Cmd+Shift+W` | Close the window. |
| `Cmd+Q` | Quit. |
| `Cmd+K` | Clear. |
| `Cmd+1` to `9` | Go to a tab. |
| In Ghostty: `Cmd+D`, `Cmd+Shift+D` | Split right, split down. |
| In Ghostty: `Cmd+Option+W` | Close the tab. |
| In Ghostty: `Cmd+[`, `Cmd+]` | Previous split, next split. |
| In Ghostty: `Cmd+Option+arrow` | Go to the split in that direction. |
| In Ghostty: `Cmd+Ctrl+arrow` | Resize the split. |
| In Ghostty: `Cmd+Up`, `Cmd+Down` | Previous prompt, next prompt. |
| In Ghostty: `Cmd+Home`, `Cmd+End`, `Cmd+PageUp`, `Cmd+PageDown` | Scroll. |
| In Ghostty: `Cmd+Enter` | Full screen. |

In other apps:

| Keys | Result |
|---|---|
| In a browser: `Cmd+[`, `Cmd+]` | Back, forward. |
| In a browser: `Cmd+Option+I` | Developer tools. |
| In a file manager: `Cmd+[`, `Cmd+]` | Back, forward. |
| In a file manager: `Cmd+Shift+.` | Show hidden files. |
| In a file manager: `Cmd+Shift+G` | Go to a folder. |
| In a file manager: `Cmd+Option+Backspace` | Delete at once, after a question. |
| In a browser, Obsidian, Slack, Discord, Signal, Thunderbird or LibreOffice: `Ctrl+A`, `Ctrl+E` | Line start, line end. |
| The same apps: `Ctrl+K` | Delete to the line end. |
| The same apps: `Ctrl+D`, `Ctrl+H` | Delete the next character, delete the previous character. |
| The same apps: `Ctrl+F`, `Ctrl+B`, `Ctrl+N`, `Ctrl+P` | Move right, left, down, up. |

GNOME shortcuts that have no Mac meaning, such as `Option+F4`, do nothing.
`Ctrl` keeps its Linux meaning outside the text keys, and code editors keep
Linux `Ctrl`. In terminals, `Option` is `Alt`, so fzf `Alt+C` and Neovim
`Alt+h`, `Alt+j`, `Alt+k` and `Alt+l` work. Right Alt (AltGr) does not change.

Config: `~/.config/xremap/config.yml`, or `$XDG_CONFIG_HOME/xremap/config.yml`
when `XDG_CONFIG_HOME` is set. It is a link to `xremap/config.yml` and reloads
after an edit.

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
| `<leader>fb` | List open buffers. |
| `<leader>fd` | Diagnostics. |
| `Alt+h`, `Alt+j`, `Alt+k`, `Alt+l` | Focus a window, in normal mode. |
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

Config: `~/.config/nvim`, or `$XDG_CONFIG_HOME/nvim` when `XDG_CONFIG_HOME` is
set. On Windows: `%LOCALAPPDATA%\nvim`. Each points to `nvim/`.

### Shell

zsh on macOS and Linux, and PowerShell 7 on Windows, share these keys. In zsh,
Tab, Up, Down and `Esc` need the **zsh** or **zsh from bash terminals**
selection. The **PowerShell 7** selection includes fzf. The other rows also work
in interactive bash when you select their tool.

| Keys | Result | Selection that it needs |
|---|---|---|
| Tab | Completion menu. | |
| Up, Down | History search with the typed prefix. | |
| `Ctrl+R` | History search. Without fzf and Atuin, zsh uses its plain search. | fzf, or Atuin, which takes `Ctrl+R` from fzf |
| `Ctrl+T` | Insert a file path. | fzf |
| `Alt+C` | Change to a folder. | fzf |
| `Esc` | vi normal mode. | |
| `z <name>` | Go to a folder that you used before. | zoxide |
| `zi` | Pick a known folder. | zoxide and fzf |
| `spf` | superfile file manager. | superfile |

With the **zsh** or **zsh from bash terminals** selection, `Cmd+Left`,
`Cmd+Right`, `Option+Left`, `Option+Right`, `Cmd+Backspace` and
`Option+Backspace` move and delete in zsh as on macOS. On Linux, they also need
the [**Mac keyboard shortcuts**](#mac-keyboard-shortcuts-linux) selection. With
the **lsd** selection, `ls`, `l`, `la`, `lla` and `lt` use `lsd`.

Put zsh changes in `~/.zshrc.local`, which the managed `.zshrc` reads when
**zsh** or **zsh from bash terminals** is selected. Put login settings in
`~/.zprofile.local`. Setup does not change these files. Keep `~/.zprofile.local`
silent and free of prompts.

The managed folders come first on `PATH`. To use another copy of a managed tool,
add its folder to the start of `PATH` in the startup file of the shell that
stays open. With **zsh from bash terminals**, a bash that a terminal starts
changes to zsh inside the managed block, so use the zsh file.

- zsh: `~/.zshrc.local` when **zsh** or **zsh from bash terminals** is selected.
  Otherwise, below the managed block in `.zshrc`.
- Interactive bash: below the managed block in `.bashrc`.
- Login bash: in the login profile that bash reads, below the line that loads
  the managed shell integration.
- PowerShell: below the managed block in `$PROFILE.CurrentUserAllHosts`.

lazydocker reads the first config folder that applies:

1. `$CONFIG_DIR`, when it is set.
2. `jesseduffield/lazydocker` in its config root, when that folder exists.
3. `lazydocker` in its config root.

The config root of lazydocker is `$XDG_CONFIG_HOME` when it is set. Otherwise
it is `~/.config` on Linux, `~/Library/Application Support` on macOS and the
roaming AppData on Windows. Setup writes `lazydocker/config.yml` to the same
root, but on macOS and Windows it ignores `XDG_CONFIG_HOME`.

For lazydocker with Podman on Linux, run
`systemctl --user enable --now podman.socket` one time. Then add this line to
the startup file of your shell, as for `PATH` above:

```bash
export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/podman/podman.sock"
```

On macOS and Windows, `podman machine start` shows how Docker API clients
connect, with the `DOCKER_HOST` value when one is necessary.

With Podman, lazydocker can show containers but miss Compose services
([upstream issue 676](https://github.com/jesseduffield/lazydocker/issues/676)).

In gh-dash, `M` runs `gh pr merge --admin` on the selected pull request. It
merges past each rule of that repository that your account can bypass: a
ruleset that lists you as a bypass actor, or classic branch protection that
does not include administrators.

### Starship git status

| Symbol | Meaning |
|---|---|
| `✓` | Clean |
| `?(n)` | Untracked files |
| `!(n)` | Changed files |
| `»(n)` | Renamed files |
| `++(n)` | Staged files |
| `✘(n)` | Deleted files |
| `⇡(n)`, `⇣(n)` | Commits ahead, behind |
| `⇕[⇡(n)⇣(n)]` | The branch diverged |
| `$` | A stash exists |

### Clipboard

Neovim and tmux copy to the system clipboard. Over SSH, with no local
clipboard tool, Neovim copies with OSC 52. Then `p` pastes the last Neovim
copy. Use the paste key of the terminal to paste the local clipboard. OSC 52
needs a terminal that allows it.

## Development

Run `make hooks` one time in each clone. [AGENTS.md](AGENTS.md) lists the test
commands and the rules for changes. [docs/RELEASING.md](docs/RELEASING.md)
describes a release. Report a vulnerability as [SECURITY.md](SECURITY.md)
describes.

## License

See [LICENSE](LICENSE). Pinned tools, the Mason registry snapshot and the Rose
Pine Moon theme for T3 keep their own licenses in [LICENSES](LICENSES).
