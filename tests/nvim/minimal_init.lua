local function script_path()
  local src = debug.getinfo(1, "S").source:sub(2)
  return vim.fn.resolve(vim.fn.fnamemodify(src, ":p"))
end

local this_file = script_path()
local repo_root = vim.fn.fnamemodify(this_file, ":h:h:h")

vim.g.mapleader = " "
vim.g.maplocalleader = " "

vim.opt.runtimepath:prepend(repo_root .. "/nvim")

local pinned_checkout = require("util.pinned_git_checkout")
local plenary_dir = repo_root .. "/tests/.cache/plenary.nvim"
local plenary_commit = pinned_checkout.locked_commit(repo_root .. "/nvim/lazy-lock.json", "plenary.nvim")
pinned_checkout.ensure({
  target = plenary_dir,
  url = "https://github.com/nvim-lua/plenary.nvim.git",
  commit = plenary_commit,
  required_file = "lua/plenary/init.lua",
})
vim.opt.runtimepath:prepend(plenary_dir)
pcall(vim.cmd, "runtime plugin/plenary.vim")

require("vim-options")

_G.TEST_REPO_ROOT = repo_root
