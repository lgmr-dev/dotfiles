# Manual checks

CI cannot check these items. It has no permission grants, no visual review, no
real GNOME session and no signed-in agent accounts. Do the checks that apply to
your change on a real machine. Run setup with the tools selected first, unless a
procedure records a state before setup.

## AeroSpace (macOS)

1. Grant Accessibility as the [README](../README.md#steps-that-setup-does-not-do)
   says.
2. Log out and in. AeroSpace starts and tiles the windows.
3. Run `aerospace config --config-path`. Then run `readlink -f` on the path
   that it prints. The result is `aerospace/aerospace.toml` in the checkout.
4. Run `aerospace reload-config --no-gui --dry-run --warnings-as-errors`. It
   exits 0 and prints no warning.
5. Alt is the Option key. In Neovim normal mode, `Alt+h`, `Alt+j`, `Alt+k` and
   `Alt+l` move between Neovim windows. In a shell, `Alt+C` opens the fzf
   directory picker. AeroSpace does not take these keys. `Ctrl+Option+H`,
   `Ctrl+Option+J`, `Ctrl+Option+K` and `Ctrl+Option+L` move the AeroSpace
   focus.

## Mac keyboard shortcuts (Linux)

Use Ubuntu on X11, after the one-time GNOME setup in the
[README](../README.md#one-time-gnome-setup).

- `Option+1` to `Option+9` opens that workspace.
- `Option+Shift+<digit>` sends the window to that workspace.
- `Ctrl+Option+L` and `Ctrl+Option+H` move to the next and previous window.
- A quick `Option+Tab` goes back to the previous window.
- `Cmd+1` selects Ghostty tab 1.

`TestNativeMacKeyboardLifecycle` proves the keys that xremap sends. This check
proves what GNOME does with them.

## Look and feel

- Ghostty uses dark Rose Pine in light mode too, with Hack Nerd Font at 13 pt
  and a translucent background.
- Windows Terminal uses the Rose Pine scheme, has no acrylic in the body and
  has acrylic in the tab row. Without a personal default profile, a new tab
  opens PowerShell 7.
- In zsh, and in PowerShell 7 in Windows Terminal, `Esc` makes the cursor a
  block, and `i` makes it a beam again.
- The tmux status bar is at the top and is readable. `Ctrl+B`, then `r`,
  reloads the configuration and shows a message.
- The Starship prompt has no opaque blocks behind the text. The terminal edge
  does not cut the last glyph of the time.
- In PowerShell, Tab opens the completion menu. The selected item is readable.

## Herdr

Run `herdr` and start three agents in separate panes.

1. Herdr shows each agent with its state.
2. Press `Ctrl+B`, then `w`. Select a pane and press Enter. Herdr focuses that
   pane.
3. Press `Ctrl+B`, then `Ctrl+2`. Herdr focuses agent 2.
4. Press `Ctrl+B`, then `a`. Herdr focuses agent 3.
5. Press `Ctrl+B`, then `Ctrl+2`. Then press `Ctrl+B`, then `Shift+A`. Herdr
   focuses agent 1.
6. On Windows, with **PowerShell 7** selected too, run
   `Write-Output dotfiles-check` in PowerShell 7. Open a new Herdr pane and type
   `Write-Output dot`. The prediction list shows the earlier command. Clear the
   line before each of these checks in that pane:
   - Type `Get-ChildItem -` and press `Tab`. The completion menu opens.
   - `Esc` makes the cursor a block, and `i` makes it a beam again.
   - `Ctrl+R` opens the history picker.

## Clipboard

Copy in Neovim and paste in a desktop app:

- macOS.
- Linux on X11 and on Wayland.
- WSL Ubuntu, in tmux, in Windows Terminal, with a paste in a Windows app.

## Language servers

- A CMake C++ project with `compile_commands.json`: hover, go to definition and
  clang-tidy diagnostics work.
- A Rust project: save a file with a Clippy lint. The Clippy diagnostic shows.
- A Python project with a venv: pyright uses the venv interpreter.
- A `.ps1` file: signature help shows while you type a call.

## Signed-in agents

Sign in to each selected agent CLI with your own account and run one prompt.
Then run **Check installation**. It reports the CLI as ready. Remove the CLI and
make sure that your sessions and sign-in stay.

## Windows

- Use a disposable Windows account. Redirect Documents, local AppData and
  roaming AppData to different folders. Put one on another drive and use a path
  with spaces. Put a personal `herdr\config.toml` that does not bind `w` in the
  redirected roaming AppData, and record its content. Record the files under
  `%USERPROFILE%\AppData`, `%USERPROFILE%\Documents` and the redirected folders.
  1. Run setup and adopt the personal file. Then check each tool:
     - Neovim: `:echo stdpath('config')` shows `nvim` in the redirected local
       AppData.
     - lazygit: `lazygit --print-config-dir` shows `lazygit` in the redirected
       local AppData.
     - Herdr: the managed `herdr\config.toml` is in the redirected roaming
       AppData. Run `herdr --session` with a session name that you did not
       use before. Split the tab with `Ctrl+B`, then `v`. `Ctrl+B`, then `w`
       opens the full navigator with the workspaces, tabs and panes. Only the
       managed config binds `w` to it.
     - PowerShell in ConsoleHost, the PowerShell ISE and the PowerShell
       Integrated Console of VS Code: `$PROFILE.CurrentUserAllHosts` is in the
       redirected Documents, and `$global:DotfilesShellReady` is `$true`.
     - The files under `%USERPROFILE%\AppData` and `%USERPROFILE%\Documents`
       match the record.
  2. Remove the tools. Setup restores the personal file and deletes the
     managed files that it created. Compare the files with the record from
     before setup.
- Install all four of Windows Terminal Store, Preview, Canary and a portable
  copy. Give each one different personal settings and record them. Select
  **Windows Terminal** in setup, then remove it. After setup and after removal,
  each personal settings file is unchanged.
