# Upgrading

## From a checkout before the history rewrite

In November 2026 the history of this repository and of Sentinel was
rewritten. Each commit has a new ID, so a checkout from before the rewrite
cannot pull. To move such a checkout:

1. If the machine still runs the v0.4.x installation (Nix and chezmoi), do not
   move the checkout: that installation links into it. Open an issue first.
2. With the checkout that you have, finish or abandon each interrupted
   operation.
3. Save each local commit and change, for example as a patch.
4. Move the old checkout away, and clone
   `https://github.com/lgmr-dev/dotfiles.git` to the same location. The former
   `luisgui1757/dotfiles` URL gives 404.
5. Check out `v2.3.0` and open setup. When setup names a step of an older
   release, such as `v1.2.0`, follow
   [From a release before v1.2.0](#from-a-release-before-v120). Otherwise
   choose **Update tools**.
6. Follow [From v2 to v3.0.0](#from-v2-to-v300).

## From v2 to v3.0.0

Release v3.0.0 imports a v2 state one time. The supported source is v2.3.0:
run its **Update tools** first. Setup checks the state and its records, not
the release that wrote them. Use `setup.sh` on macOS and Linux, and
`setup.ps1` on Windows. Migrate the machines in this order: Ubuntu and WSL, then the Mac,
then Windows.

`<state>` is `${XDG_STATE_HOME:-~/.local/state}/dotfiles` on macOS and Linux,
and `%LOCALAPPDATA%\dotfiles` on Windows.

### Steps on each machine

1. Preserve your local changes. Check out `v2.3.0`:

   ```bash
   git fetch --tags
   git checkout v2.3.0
   ```

2. Open setup and choose **Update tools**. Finish or abandon each interrupted
   operation. Run **Check installation**, and fix each problem that it reports.
3. Quit Neovim. Keep it closed until the import is complete. After step 4, the
   new configuration runs with the v2 runtime until the switch.
4. Get release v3.0.0. Use the tag, because a later release on `main` no
   longer has the import:

   ```bash
   git fetch --tags
   git checkout v3.0.0
   ```

5. Run setup with no argument. Setup finds the v2 state and shows the import
   for review. It changes nothing before you approve.
6. Read the review. It shows these parts:
   - the plan of the private builds and the targets
   - **Records of release v2**, with the result for each record
   - the agent CLIs, and the requirements that only they have, that the
     first confirmed run after the import installs
   - the applications that stay on release v2 in this run (macOS only)
   - the folders of release v2 that stay
   - the folder that holds the restore set, `<state>/v2-restore`
7. Choose **Apply changes**.
8. When the report shows that the import is complete, run **Check
   installation**. Open a new terminal. Check reports a selected agent CLI,
   and a requirement that only it has, as missing. When the CLI uses npm,
   Check also reports that the shell profiles need the current content. Its
   command is not on `PATH` until the first confirmed run after the import
   installs it and corrects the shell profiles. That run closes the v2
   fallback.
9. To get later releases, check out `main` again after the fallback closes.
   The first confirmed run that changes something closes it.

Without the menu, `./setup.sh plan` prints the same review, and
`./setup.sh apply --yes` runs the import. The import takes no `--select`,
`--remove-shared` or `--replace` flag. Before the import, `./setup.sh check`
prints the review and returns exit code 1.

### What the import does

The import has three stages.

1. **Build.** Setup builds the private tools again in `<state>/tools`, beside
   the v2 payloads. This includes the new Neovim runtime. It changes no system
   package and no Sentinel file.
2. **Verify.** Setup checks each new build from its final path. When a build
   fails, release v2 stays active, and you can run setup again with either
   checkout.
3. **Switch.** Setup saves each target that the switch can change in
   `<state>/v2-restore`. Then it publishes the schema-2 state and moves the
   shell initialization, the launchers, the links and the Neovim runtime link
   to the new builds.

The import does not move the T3 background service, because `restore-v2`
cannot give it back. When that service runs an older `t3`, Check reports it
after the import. Your next confirmed run moves the service and closes the v2
fallback.

The import stops before the switch when one of these conditions applies.
Release v2 then stays active. Correct the condition with the `v2.3.0`
checkout, then start again at step 4.

- The v2 state has an interrupted operation or a record that v2.3.0 does not
  read.
- A system package that a selected tool needs is missing or needs a repair.

If the switch stops before its end, the state stays in the import. Run setup
again and choose **Complete the import** or **Restore release v2**. Without
the menu, use `./setup.sh apply --yes` or `./setup.sh restore-v2 --yes`.

### What changes

- The state file has schema 2. The v2.3.0 setup refuses it.
- The commands change. `machine` is gone. Automation uses `plan`,
  `apply --yes`, `update --yes` and `check`.
- There is no **Resume** and no **Abandon**. After an interruption, run setup
  again.
- Setup never removes a system package or a vendor application. The review
  shows a removal command for a recorded package that nothing needs, and you
  run it.
- Setup records a system package only when release v2 installed it and it is
  there now. Other packages get no record, and setup never changes them.
- Claude Code, Codex, Copilot, OpenCode and Pi come from a package channel:
  Homebrew on macOS and the npm prefix `<state>/npm-global` on Linux and
  Windows. Pi uses npm on all systems. The import does not build their v2
  payloads again, and the first confirmed run after the import installs the
  channel package.
  The managed shell then finds the command of the channel first. It also sets
  `NPM_CONFIG_PREFIX` to the npm prefix, so a vendor updater writes there. A
  CLI that starts outside the managed shell can still use the default npm
  prefix. The variable also replaces a personal `prefix` in `~/.npmrc`, so a
  personal `npm install -g` in the managed shell goes into
  `<state>/npm-global`. When you untick the last npm CLI, that folder leaves
  `PATH`, and your packages stay there without a command on `PATH`.
- Setup turns off no vendor updater, except the updater of the T3 Code app
  on Linux. The next apply or update gives back the earlier values of the
  VS Code `update.mode`, the T3 `enableProviderUpdateChecks` and the Kiro
  `app.disableAutoupdates` fields. Kiro CLI and Zen on Linux update
  themselves in their private folders. After such an update, a repair or a
  removal keeps the updated build folder in `<state>` and names it in a
  note. Delete that folder yourself.
- The old Sentinel records of dotfiles 1.0 go away. The Sentinel install and
  `<state>/sentinel/record.json` stay as they are. The first later Sentinel
  release moves the v2 checkout aside one time, and Check reports that folder.

### What stays

- Your selection and your kept resources.
- Your content. For a target that you changed, setup keeps your content and
  records only its baseline. Setup asks before it replaces such a target.
- The system packages and the Sentinel files.
- The folders of release v2 in `<state>`: `packages`, `nvim-sync`,
  `configuration`, `profiles` and `recovery`. Setup never deletes them.
  Delete them yourself after the fallback closes. Check then names each
  folder that no recorded target or baseline uses.
- On the Mac, VS Code, Ghostty and OpenWhispr. See the next section.

### The three Mac applications

In the import run, VS Code, Ghostty and OpenWhispr keep their v2 payloads and
their v2 commands. Release v3 installs them from the Homebrew casks
`visual-studio-code`, `ghostty` and `openwhispr`.

A later **Update tools** run offers each cask install in its review.
**Choose tools** keeps the v2 payload. Each move is one reviewed decision.
Quit the application first.
Setup installs the signed app in `/Applications` and verifies it. Then it
moves the `code` or `ghostty` command to the new app and releases the v2
application link. Setup keeps and reports a v2 entry that you changed.
The next apply or update releases the VS Code `update.mode` field also while
the v2 payload is the active app, so VS Code can update that payload before
the cask move. This changes only the payload that a later `restore-v2` gives back.

The first confirmed run that changes something closes the v2 fallback. A cask
move is such a change. Do it only when the Mac works with release v3.

### Go back to release v2

`restore-v2` is available from the switch until the fallback closes.

1. Run `./setup.sh restore-v2`. It prints the preview and changes nothing.
2. Run `./setup.sh restore-v2 --yes`. Setup gives back the saved targets and
   removes the targets that the switch created. Then it publishes the saved
   v2 state. It keeps each target that you changed after the switch. In the
   menu, **Restore release v2** lets you select the changed targets that it
   replaces, and it saves your content first.
3. Run `git checkout v2.3.0`. Open setup and run **Check installation**.

If `restore-v2` stops before it publishes the v2 state, release v3 stays
active. Resolve the items that it lists and run the same command again. The
private builds in `<state>/tools` and the restore set stay. Delete them
yourself when you do not need them.

The first confirmed **Choose tools** or **Update tools** run that changes
something closes the fallback, immediately before its first change. A run
that changes nothing keeps the fallback open. The preview of a run that
closes the fallback shows this line:
`This closes the v2 fallback: after you confirm this run, restore-v2 is not
available. The v2 folders stay for your cleanup.` **Check installation** does
not close the fallback.

Release v3.1.0 deletes the import and `restore-v2`. Import each machine and
close each fallback before you update to v3.1.0. An older state then gets an
error that names the v3.0.0 tag.

## Releases before v3.0.0

The sections below describe the v2 installer and older releases. Their
Resume, Abandon, journal and receipt steps apply only to a v2 checkout, up to
`v2.3.0`. Use them to finish v2 work before the import.

## From a release before v1.2.0

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

Release v2 reads the installer states that v1.2.0 and later leave on a
machine. Update an older machine to v1.2.0 first. The steps are the same on each
platform. Use `setup.sh` on macOS and Linux, and `setup.ps1` on Windows.

The Sentinel step of `v1.2.0` no longer works. That release asks for Sentinel
at an address that now gives 404 and pins a commit that the rewritten Sentinel
history does not have. A machine with the Sentinel files that dotfiles 1.0
copied, or with a Sentinel install of dotfiles v1.0.1 or v1.1.0, has no tested
path to this release. Open an issue before you update such a machine.

From v1.0.0, v1.0.1 or v1.1.0:

1. With the checkout that you have, finish or abandon each interrupted
   operation.
2. Check out `v1.2.0`. Open setup and choose **Update tools**. Run **Check**, and
   fix each problem that it reports.
3. Check out `v2.3.0`. Open setup and choose **Update tools**.
4. Follow [From v2 to v3.0.0](#from-v2-to-v300).

From v0.4.x (Nix and chezmoi), after the history rewrite: keep the old
checkout in place, because the v0.4.x installation links into it, and open an
issue first. These were the steps before the rewrite:

1. Preserve your local changes. Check out `v1.0.1` and run `./migrate.sh` or
   `.\migrate.ps1`. Finish all phases, also the runtime retirement and the final
   Check. The [v1.0.1 upgrade guide](https://github.com/lgmr-dev/dotfiles/blob/v1.0.1/docs/UPGRADING.md)
   describes each phase.
2. Continue with step 2 above.

Some records need a step that only v1.2.0 can do: the records of unreleased
builds. Setup does not change such a record. It shows the resource and the
v1.2.0 step. For most of these records, the whole request stops before any
change. An old package generation only makes its own resource wait. Do the step
with the `v1.2.0` checkout, then update to `v2.3.0` again. The Sentinel files that
dotfiles 1.0 copied also stop setup, and an unticked Sentinel only makes its own
resource wait. Their v1.2.0 step no longer works: see the start of this section.

Setup releases its record of Flatpak, and Flatpak stays installed.

Setup reports the marks of an earlier installation that migrate did not retire.
It does not use a Homebrew prefix that nix-homebrew still manages. Migrate keeps
its records and recovery copies in the installer state folder. Use the v1.0.1
checkout to examine them.

## Windows

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

The new Windows installer discovers actual known folders independently, including
redirected Documents and Start Menu Programs. Neovim uses a directory junction;
other configuration uses copies/scoped settings. Developer Mode is not required.
Windows Terminal manages only its pinned stable unpackaged instance. Existing
Store, Preview and Canary installations remain personal. If that instance still
contains ambiguous legacy combined actions, launch it once to let Terminal migrate
its own settings, then retry the reviewed setup.

## Interruptions and conflicts

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

An unfinished transaction from a released old installer must first be recovered
with that exact retained release and recovery directory. Recover an unfinished
migrate operation with the v1.0.1 checkout.

For a new installer interruption, finish recovery **before updating the checkout**.
Resume requires the original installer executable and its matching checkout,
including the original configuration sources. If neither has changed, reopen the
same `setup` entrypoint and use its recovery menu. Restoration uses
saved physical artifacts without overwriting newly created personal files;
abandonment is offered only when the provider can prove it safe. Neither action
is a general substitute for resuming with the original executable.

The recovery diagnostic's **executable SHA-256** identifies the executable's
bytes, not a Git revision. The cache filename uses a different build-input key;
do not put the reported digest into a guessed filename or pass it to `git checkout`.
If you already updated, preserve your edits and recover the original matching
checkout contents at the original location from your retained revision/history.
Keep the original account and state-location settings. Locate the retained
executable by hashing the cache entries, replacing the placeholder with the full
64-character digest from the diagnostic:

```bash
wanted='EXECUTABLE_SHA256_FROM_DIAGNOSTIC'
cache="${XDG_CACHE_HOME:-$HOME/.cache}/dotfiles/bootstrap"
for candidate in "$cache"/dotfiles-*; do
  [ -f "$candidate" ] && [ -x "$candidate" ] && [ ! -L "$candidate" ] || continue
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum < "$candidate" | awk '{print $1}')
  else
    actual=$(shasum -a 256 < "$candidate" | awk '{print $1}')
  fi
  [ "$actual" != "$wanted" ] || printf '%s\n' "$candidate"
done
```

```powershell
$wanted = 'EXECUTABLE_SHA256_FROM_DIAGNOSTIC'
$cache = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'dotfiles/bootstrap'
Get-ChildItem -LiteralPath $cache -Filter 'dotfiles-*.exe' -File |
    Where-Object { -not ($_.Attributes -band [IO.FileAttributes]::ReparsePoint) } |
    ForEach-Object {
        if ((Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash -ieq $wanted) {
            $_.FullName
        }
    }
```

Run only the matching executable from your retained trusted cache, explicitly
binding its original checkout. For a migrate transaction, use the v1.0.1
executable and checkout, and `migrate` instead of `setup`:

```bash
DOTFILES_CHECKOUT='/absolute/path/to/original-checkout' DOTFILES_ENTRYPOINT=setup \
  '/exact/matching/cache/executable'
```

```powershell
$oldCheckout, $oldEntrypoint = $env:DOTFILES_CHECKOUT, $env:DOTFILES_ENTRYPOINT
try {
    $env:DOTFILES_CHECKOUT = 'C:\absolute\path\to\original-checkout'
    $env:DOTFILES_ENTRYPOINT = 'setup'
    & 'C:\exact\matching\cache\executable.exe'
} finally {
    $env:DOTFILES_CHECKOUT, $env:DOTFILES_ENTRYPOINT = $oldCheckout, $oldEntrypoint
}
```

If no cached executable matches, retain the transaction and recover the original
binary or reproduce its exact original build; verify the required executable
SHA-256 before resuming. A matching checkout name or Git revision alone does not
prove the executable identity. Do not delete state, profile locks or journals to
manufacture a clean install. A changed file, unreadable baseline or live consumer
remains a visible action item until its real cause is resolved.

## Later updates and removal

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

OpenWhispr, Obsidian, Tailscale and Zen are new optional selections; updating
the checkout does not select them automatically. Consult the README platform
table for current availability. Existing applications and personal notes,
browser profiles, dictation settings and Tailscale credentials are not adopted
implicitly. Tailscale is removed without package purge. Finish pending native
operations with their original executable before advancing the checkout.

First complete any pending operation with its original executable and checkout.
Then update the checkout to a reviewed revision, open `setup.sh`/`setup.ps1` and
choose **Update tools**. Updates preserve your selections and reconcile
only the declared pins/native packages. Complete Update before opening
managed Neovim after changing checkout pins: Lazy pin drift stops configured
startup, and Mason registry drift disables its language-server/formatter setup.
A failed update leaves those mismatches visible until repair succeeds; ordinary
editor startup never rewrites the published generation.

Untick tools in **Choose tools** to remove them and review the shared-dependency
choices on the confirmation. Personal data and pre-existing packages are
preserved; unchanged owned resources are removed/restored surgically.

Claude Code, Codex CLI, GitHub Copilot CLI, OpenCode CLI and Pi are separate
selections. Homebrew installs them on macOS, except Pi. npm installs them on
Linux and Windows, and Pi on all systems, into the private prefix
`<state>/npm-global`. Authentication, sessions and personal CLI settings stay
local. Setup turns off none of their updaters. Their own updaters, T3's
**Update all** and setup's **Update tools** all use the same channel. The
managed shell sets `NPM_CONFIG_PREFIX` to the npm prefix, so each
`npm install -g` of that shell goes there. A CLI that starts outside the
managed shell can still use the default npm prefix. A copy
that you installed yourself stays untouched. Remove it with its own tool if
you no longer want it.

Kiro CLI is a separate selection on macOS and Linux. It is not offered on Windows,
where Kiro ships it only as an MSI installer; install it yourself there if you want
it (Sentinel rules and skills also go to it). If
you installed Kiro CLI yourself, the dotfiles copy takes precedence in configured
shells and your copy is left alone; remove it with its own uninstaller if you no
longer want it. Kiro CLI updates itself in its private copy. Setup writes no
Kiro setting, and the next apply or update gives back an
`app.disableAutoupdates` value that an earlier release set.

v1.0.0 removed the old Pi setup, with its copied themes, keybindings and
Sentinel target. **Pi coding agent** is a separate selection again. Setup
installs only the pinned Pi binary and never writes `~/.pi`. A Pi that its own
installer or a package manager installed stays outside this installer's
ownership, and so does your personal data. Keep an old checkout if a personal Pi
configuration still links to it.
To test an earlier unreleased native-installer revision, first remove Pi and its
old Sentinel selection with that exact revision. Finish any pending operation
there before you advance. v1.0.1 migrate retires the released Pi policy file.
Never discard state or recovery journals.

The POSIX launchers create private cache/staging files under umask `077`, then
restore the caller's umask before starting the installer. They do not change your
shell's file-creation policy.
Both launchers isolate the compiler's module/build caches; personal Go settings
remain intact when the installer starts.

For historical v0.1.0-to-v0.4.4 procedures, read
[the immutable former guide](https://github.com/lgmr-dev/dotfiles/blob/2ae8f3960e198bb12854627e980ad1903723e086/docs/UPGRADING.md).
Those commands belong to their corresponding release, not this installer.

Desktop app additions (2026-10-13 candidate): select each independently through
setup. Linux Obsidian uses the official portable build, started without
Chromium's sandbox (disclosed before approval).
Linux OpenWhispr amd64 uses the official portable archive: its upstream launcher
may disable the Chromium sandbox on restricted-userns systems, disclosed before
approval. No Flatpak or Linux arm64 build is currently published. Zen Linux
updates itself and uses a stable personal profile across package generations.
Tailscale uses normal package removal, preserving service configuration and state;
removing machine-wide owned packages requires the separate removal choice.

Setup does not set the VS Code `update.mode` preference. On Linux, Update keeps
a later Code version that you installed. The next apply or update gives back a
value that an earlier release set. Check reports an `update.mode: none` that
remains.


## Sentinel rules and skills

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

The Sentinel rules and skills selection runs the installer of the latest
Sentinel release. Before you update the checkout, finish or abandon an
interrupted Sentinel operation with the release that started it. Follow
[Interruptions and conflicts](#interruptions-and-conflicts).

The Sentinel files that dotfiles 1.0 copied needed the handover of v1.2.0, and
that handover no longer works after the Sentinel history rewrite. See
[From a release before v1.2.0](#from-a-release-before-v120).

Sentinel puts skills for Codex, Copilot and OpenCode in `~/.agents/skills` and
Kiro files in `${KIRO_HOME:-~/.kiro}`. Copilot CLI reads `~/.agents/skills` also
when you set `COPILOT_HOME`.

## T3 Code

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

The **T3 Code** selection now installs the desktop app on macOS and on
Ubuntu/Debian. The earlier selection keeps its standalone `t3` package and is
now named **T3 Code server**. A saved selection keeps the server and does not
add the app. To add the app, tick **T3 Code** in **Choose tools**. On Windows,
the same choice installs the signed per-user app. An app that you installed
yourself, for example with `winget install T3Tools.T3Code`, stays yours: setup
uses it and applies only the settings and the theme.

Both T3 selections now set some T3 settings and the Rosé Pine Moon theme. The
README lists them. When `~/.t3/userdata/settings.json` already has one of these
fields, **Update tools** shows `integration.t3-code` for adoption. Adopt it to
apply the settings. Your other settings stay.

T3 Code server is the earlier optional selection, never an automatic migration or provider
replacement. It uses the official standalone package with a browser UI on Apple
Silicon macOS, Ubuntu/Debian amd64/arm64 and Windows amd64. The fixed stable
`v0.1.13` pin supplies Orchestrator V2. Finish any pending nightly installation
with its original checkout first; then stop T3, update the checkout and choose
**Update tools** to replace the managed nightly with stable. Personal
T3 state stays outside the package; back it up before running a newer server.

Run `t3` in a fresh terminal, then configure a supported provider when ready
to run agents. Existing Codex/Claude CLI logins are supported; T3's Connect with
ChatGPT can instead install its own managed Codex runtime. Codex and Claude Code
remain independent installer choices. Stop T3 before Update, Repair or Remove. No service or authentication is
configured. Existing binaries and personal `~/.t3`/`T3CODE_HOME`, conversations,
credentials, project data and the settings that setup does not own are not
adopted or removed. Use the
installer's lifecycle for its private package; T3's own install/update/uninstall
commands manage a different installation layout.


Before launching V2 against an existing T3 home, stop the server and copy its
`userdata` directory to a safe backup. Upstream copies the V1 database once into
V2; later conversations diverge while settings, attachments and workspaces are
shared. Use `t3 --base-dir /path/to/separate-t3-home` (or `T3CODE_HOME`) for an
isolated trial. This installer does not perform or verify that upstream migration.
For dotfiles-managed Codex/Claude, use dotfiles Update, not the provider Update
or Update all buttons in T3; those can invoke the CLI's own updater.

### Zen macOS native application

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

The macOS selection now uses Homebrew's official `zen` cask and normal browser
updates. Existing authentic app bundles are reused without acquiring removal
rights. Finish an interrupted earlier operation using its original checkout
before changing revisions; keep all journals and failed generations.

The new installation does not edit profiles, `profiles.ini`, `installs.ini`,
preferences or default-browser registration. Zen handles its own profile setup;
a browser version older than an existing profile can display a downgrade warning.
Quit all Zen copies before changing the native installation. Remove preserves
personal profiles and caches and requires per-item approval. It verifies the
recorded app's signer and bundle ID, but a manual reinstall from the same developer
at the same path is indistinguishable from a normal browser update. An unverified
app, changed uninstall recipe or an existing shared `zen` command blocks removal.

### Windows Neovim formatter correction

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

Windows now uses standalone Gersemi and clang-format archives at the same pinned
versions as the POSIX Mason tools. An approved Update builds a fresh Neovim
runtime and installs those automatic prerequisites; no new checkbox is needed.

If Neovim synchronization failed before publishing its runtime, Abandon preserves
the partial generation and journal so setup can start a fresh operation with the
corrected checkout. A previously abandoned operation no longer traps Neovim in
Pending. If publication itself was interrupted, recover that exact operation
with its original checkout before abandoning or changing source. Never delete
the journal or partial generation to bypass recovery. Abandonment uses the
existing provider finalization order: it may finish cleanup of independently
verified obsolete archive generations before refusing an interrupted Neovim
publication. That refusal preserves the Neovim publication and recovery evidence.
If saved evidence is damaged, Check names its location and keeps unrelated tools
available. An active operation with unreadable publication evidence cannot be
abandoned safely; preserve it for recovery rather than deleting its journal.

### Windows VC++ registry reconciliation

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

Build Tools installation can leave differing VC++ version entries across the
Windows registry views. Setup now accepts the newer entry only when the installed
bundle, both MSI providers and the runtime DLL versions agree. Older entries are
preserved and disclosed, and block runtime removal. Other conflicts still fail.
Completed receipts from the earlier adapter remain readable. Finish an interrupted
old VC++ operation with its original checkout before updating; its saved command
cannot be reinterpreted as the new recipe.


### Windows legacy profile ownership

This section applies to release v3 and to a v2 checkout.

An earlier elevated setup can leave Git configuration or a PowerShell profile
owned by `BUILTIN\Administrators`. Windows may let your normal account edit its
contents but refuse to assign that owner to a replacement file. Setup preserves
the original file and its permissions, removes its refused staged copy, and
reports the failed step. Repeating the same non-elevated attempt cannot fix
that refusal.

Open PowerShell as administrator **under the same Windows account**, return to
the same checkout, and run `./setup.ps1` again. Review the plan and approve it.
After that file is written, leave the elevated
terminal and run setup from a normal PowerShell window to review remaining work.
Do not approve an entire new installation as administrator for this exception.
With a v2 checkout, choose Resume in the elevated run.

Setup never takes ownership or elevates profile writes automatically. You can
instead explicitly resolve the file's ownership outside setup if that is your
intended policy. Preserving an administrator-owned file may require the same
authority for later changes, removal or restoration of that file; ordinary Check
and unrelated tool selections do not require elevation.
This elevated route applies to `BUILTIN\Administrators`. For another owner, resolve
ownership explicitly outside setup; administrator elevation alone is not a
general way to preserve an arbitrary owner SID.

### Private Python tools and existing terminal sessions

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

The managed `latex2text` and `yamllint` commands now use their own command-only
directories. Their private Python/pip executables no longer enter your shell PATH.
Update replaces these two tool generations and the shell integration; the selected
base Python stays unchanged. Existing saved operations retain their approved recipe.
After Update, open a fresh terminal from the desktop and restart applications that
launch shells so they inherit the new command paths.

Windows private Python preparation also disables pip configuration
using Python's exact null-device spelling. This prevents machine or environment
configuration from changing the pinned installation. For interrupted operations,
finish recovery with the original checkout before updating.

Windows retirement in v1.0.1 migrate can remove multiple released PATH entries
in one approved plan while preserving unrelated entries. If an older interrupted
retirement reports that a later tool changed after approval, abandon that
remaining plan through v1.0.1 migrate recovery, then review a fresh retirement
plan. Completed removals and their preserved evidence remain recorded.

Personal shell edits may use different line endings from the managed
block without triggering a repair. Existing UTF-16 profiles retain their encoding;
saved marked blocks remain readable for interrupted recovery even though the
journal fragment omits the full file's BOM.

### Continuing removal after restoring personal settings

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

Restoring an adopted settings file completes removal of that integration even
when the personal file remains present. A subsequent removal preview releases
its former prerequisites when the saved completion and restored baseline still
match. Personal files remain in place. A new edit or unavailable recovery evidence
keeps the affected dependencies protected without erasing the earlier completion
record; restore the evidence and review a fresh plan before continuing.
For an intentional settings edit, explicitly select and adopt that configuration,
then remove it again to establish the edited settings as the new personal baseline.
Reselecting without adoption preserves the earlier removal record; any unresolved
adoption or evidence requirement still appears as pending work.

Finish an interrupted operation with its original checkout before changing source.
When no resource remains in flight, public Abandon can archive the finished part
and preserve its receipts, followed by the corrected checkout and a fresh removal
review. Never edit state or delete recovery journals to bypass this boundary.
Older unreleased native builds could replace the completed-removal status with
retained status. Those records remain conservative: explicitly select and adopt
the affected configuration, then remove it again to establish a new verified
lifecycle. The released chezmoi/Nix migration uses the separate v1.0.1 migrate workflow.

## A personal Homebrew Zen without its app

This section applies only to a v2 checkout (`v2.3.0` or older). Release v3 has
no such action.

If you installed Zen yourself through Homebrew and then removed only its app,
restore it with
`HOMEBREW_NO_AUTOREMOVE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 brew reinstall --cask zen`,
or remove the stale record with
`HOMEBREW_NO_AUTOREMOVE=1 brew uninstall --cask zen` before selecting it in setup.
These environment settings prevent unrelated dependency removal and, for
reinstall, automatic package/cache cleanup. Setup does not adopt your existing
native app or its package record.
