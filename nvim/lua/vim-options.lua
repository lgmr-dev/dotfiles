local M = {}

vim.opt.expandtab = true
vim.opt.tabstop = 2
vim.opt.shiftwidth = 2
vim.opt.softtabstop = 2

vim.opt.number = true
vim.opt.relativenumber = true

vim.opt.termguicolors = true
vim.opt.signcolumn = "yes"
vim.opt.undofile = true
vim.opt.updatetime = 250
vim.opt.timeoutlen = 400
vim.opt.splitright = true
vim.opt.splitbelow = true
vim.opt.scrolloff = 16
vim.opt.ignorecase = true
vim.opt.smartcase = true
vim.opt.confirm = true

vim.opt.mouse = ""
vim.opt.mousescroll = "ver:0,hor:0"
vim.opt.mousefocus = false
vim.opt.mousemoveevent = false

vim.opt.list = true
vim.opt.listchars = { tab = "▸ ", lead = "·", trail = "·", nbsp = "␣" }

vim.opt.clipboard = "unnamedplus"

local function session(name)
  return vim.env[name] ~= nil and vim.env[name] ~= ""
end

function M._has_clipboard_provider()
  local function available(...)
    for _, command in ipairs({ ... }) do
      if vim.fn.executable(command) ~= 1 then
        return false
      end
    end
    return true
  end
  return available("pbcopy", "pbpaste")
    or available("win32yank.exe")
    or available("clip", "powershell")
    or (session("WAYLAND_DISPLAY") and available("wl-copy", "wl-paste"))
    or (session("DISPLAY") and (available("xclip") or available("xsel")))
    or (session("TMUX") and available("tmux"))
end

function M._use_osc52_over_ssh()
  if vim.g.clipboard ~= nil or not (session("SSH_TTY") or session("SSH_CONNECTION")) then
    return
  end
  if M._has_clipboard_provider() then
    return
  end
  local osc52 = require("vim.ui.clipboard.osc52")
  local last = { {}, "v" }
  local function copy(register)
    local send = osc52.copy(register)
    return function(lines, regtype)
      last = { lines, regtype }
      send(lines)
    end
  end
  local function paste()
    return last
  end
  vim.g.clipboard = {
    name = "OSC 52 over SSH",
    copy = { ["+"] = copy("+"), ["*"] = copy("*") },
    paste = { ["+"] = paste, ["*"] = paste },
  }
end
M._use_osc52_over_ssh()

function M._warn_if_missing_clipboard_provider()
  if vim.g.clipboard ~= nil and vim.g.clipboard ~= false then
    return
  end
  if M._has_clipboard_provider() then
    return
  end
  vim.notify(
    "clipboard: no provider on PATH for this session.\n"
      .. "Run dotfiles and select Neovim to install its clipboard helpers.\n"
      .. "A headless session needs a terminal clipboard transport or an existing bridge.\n"
      .. "See :help clipboard-osc52, or set vim.g.clipboard for a custom provider.",
    vim.log.levels.WARN
  )
end

vim.api.nvim_create_autocmd("VimEnter", {
  once = true,
  callback = function()
    vim.defer_fn(M._warn_if_missing_clipboard_provider, 500)
  end,
})

vim.keymap.set("n", "<leader>lt", function()
  vim.wo.relativenumber = not vim.wo.relativenumber
end, { noremap = true, silent = true })

vim.keymap.set("n", "<leader>ch", ":nohlsearch<CR>", { noremap = true, silent = true })

vim.keymap.set("n", "<leader>qq", ":cclose<CR>", { noremap = true, silent = true })

vim.api.nvim_create_autocmd("ColorScheme", {
  pattern = "*",
  callback = function()
    vim.cmd("highlight Normal ctermbg=NONE guibg=NONE")
    vim.cmd("highlight NormalNC ctermbg=NONE guibg=NONE")
    vim.cmd("highlight SignColumn ctermbg=NONE guibg=NONE")
    vim.cmd("highlight EndOfBuffer ctermbg=NONE guibg=NONE")
  end,
})

vim.keymap.set("n", "<A-h>", "<C-w>h", { noremap = true, silent = true })
vim.keymap.set("n", "<A-j>", "<C-w>j", { noremap = true, silent = true })
vim.keymap.set("n", "<A-k>", "<C-w>k", { noremap = true, silent = true })
vim.keymap.set("n", "<A-l>", "<C-w>l", { noremap = true, silent = true })

vim.api.nvim_create_user_command("WNF", function()
  vim.b.skip_format_on_save = true
  vim.cmd.write()
end, { desc = "Write without running formatters" })
vim.cmd([[cnoreabbrev <expr> wnf (getcmdtype() == ':' && getcmdline() ==# 'wnf') ? 'WNF' : 'wnf']])

vim.api.nvim_create_autocmd("BufWritePost", {
  group = vim.api.nvim_create_augroup("WnfClearSkipFlag", { clear = true }),
  callback = function(args)
    vim.b[args.buf].skip_format_on_save = nil
  end,
})

vim.filetype.add({
  filename = {
    [".curlrc"] = "conf",
  },
  extension = {
    curlrc = "conf",
  },
})

pcall(vim.api.nvim_del_user_command, "EditQuery")

vim.api.nvim_create_user_command("E", function(opts)
  if opts.args == "" then
    vim.cmd("Explore")
  else
    vim.cmd("edit " .. vim.fn.fnameescape(opts.args))
  end
end, { nargs = "?", complete = "file", desc = "Open netrw, or edit the given file" })

return M
