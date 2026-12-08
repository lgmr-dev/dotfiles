# Upgrading

Use this guide in one of these cases:

- Your checkout is from before the history rewrite of November 2026.
- Your machine runs a release before v1.2.0.
- An operation stopped, and you already updated the checkout.

For a normal update, see the [README](../README.md).

## From a checkout before the history rewrite

In November 2026 the history of this repository and of Sentinel was rewritten.
A checkout from before the rewrite cannot pull.

1. If the machine still runs the v0.4.x installation (Nix and chezmoi), stop
   here and open an issue. That installation links into the checkout, so do
   not move it.
2. With the checkout that you have, finish or abandon each interrupted
   operation.
3. Save each local commit and change, for example as a patch.
4. Move the old checkout away. Clone `https://github.com/lgmr-dev/dotfiles.git`
   to the same location. The old `luisgui1757/dotfiles` URL gives 404.
5. Open setup. If setup names a step of an older release, such as `v1.2.0`,
   follow [From a release before v1.2.0](#from-a-release-before-v120).
   Otherwise choose **Update tools**.

A Sentinel install of Sentinel v0.4.0 or v0.5.0 from before the rewrite
records a commit that GitHub no longer has. Repair and removal of that install
work only while its checkout in the state folder is complete, so keep it.

- If **Check installation** reports no problem, **Update tools** moves the
  install to the latest Sentinel release.
- If **Check installation** reports Sentinel differences, **Update tools**
  repairs first, from the complete checkout. Run **Update tools** a second
  time to install the latest release.

## From a release before v1.2.0

The current release reads only the states that v1.2.0 and later leave on a
machine. Update an older machine to v1.2.0 first.

The Sentinel step of v1.2.0 no longer works: its Sentinel URL gives 404, and
its pinned commit is not in the rewritten Sentinel history. Open an issue
before you update a machine that has one of these:

- the Sentinel files that dotfiles 1.0 copied
- a Sentinel install of dotfiles v1.0.1 or v1.1.0

From v1.0.0, v1.0.1 or v1.1.0:

1. With the checkout that you have, finish or abandon each interrupted
   operation.
2. Check out `v1.2.0`. Open setup and choose **Update tools**. Run **Check
   installation** and fix each problem that it reports.
3. Check out `main`. Open setup and choose **Update tools**.

From v0.4.x (Nix and chezmoi):

1. Keep the old checkout in place.
2. Open an issue.

For reference only, the
[v1.0.1 upgrade guide](https://github.com/lgmr-dev/dotfiles/blob/v1.0.1/docs/UPGRADING.md)
and [the former guide](https://github.com/lgmr-dev/dotfiles/blob/2ae8f3960e198bb12854627e980ad1903723e086/docs/UPGRADING.md)
describe the old migrate path. Migrate keeps its records and recovery copies
in the installer state folder. Use the v1.0.1 checkout to examine them.

Some records, such as those of unreleased builds, need a step that only v1.2.0
can do. Setup shows the resource and that step, and does not change the
record. Do the step with the `v1.2.0` checkout, then update to `main` again.

## Resume an interrupted operation

Resume needs the original installer executable and its original checkout. Do
not update the checkout before you finish the operation. If neither changed,
open the same `setup` again and use its recovery menu. Never delete state,
locks or journals to get a clean install.

If you already updated, save your edits. Then check out the commit that you
used before the update, for example from `git reflog`. Restore each local edit
of a configuration source that you had when you approved the operation. Keep
the same location, account and state settings.

If setup reports an executable SHA-256, use it to find the original executable.
The SHA-256 is the hash of the executable bytes, not a Git revision and not the
cache file name. Find the matching executable in the bootstrap cache. Replace
the placeholder with the full 64-character digest:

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

Run that executable with its original checkout. The commands below resume a
setup operation:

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

For a migrate operation, use the v1.0.1 executable and checkout, and change
`DOTFILES_ENTRYPOINT` from `setup` to `migrate` in the command.

If no cached executable matches, keep the state folder and the interrupted
operation. Get the original binary back, or rebuild it exactly, and check its
SHA-256 before you resume. A matching checkout or Git revision does not prove
that the executable is the same.
