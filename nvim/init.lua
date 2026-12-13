vim.g.mapleader = " "
vim.g.maplocalleader = " "

local function config_dir()
  local src = debug.getinfo(1, "S").source:sub(2)
  return vim.fn.fnamemodify(vim.fn.resolve(src), ":p:h")
end

local pinned_checkout = require("util.pinned_git_checkout")
local managed_runtime = require("util.managed_runtime")
local read_only = managed_runtime.read_only()
local lazypath = managed_runtime.path("lazy/lazy.nvim")
local lockfile = vim.env.DOTFILES_NVIM_LOCKFILE or (config_dir() .. "/lazy-lock.json")
local lazy_commit, lazy_branch = pinned_checkout.locked_identity(lockfile, "lazy.nvim")
local lazy_checkout = {
  target = lazypath,
  url = "https://github.com/folke/lazy.nvim.git",
  commit = lazy_commit,
  branch = lazy_branch,
  required_file = "lua/lazy/init.lua",
}
if read_only then
  local valid, reason = pinned_checkout.verify(lazy_checkout)
  if not valid then
    error(managed_runtime.repair_message("lazy.nvim " .. reason), 0)
  end
  local lock = vim.json.decode(table.concat(vim.fn.readfile(lockfile), "\n"))
  for name in pairs(lock) do
    assert(name:match("^[%w_.-]+$"), "invalid plugin lock name")
    local stat = vim.uv.fs_stat(managed_runtime.path("lazy/" .. name))
    if not stat or stat.type ~= "directory" then
      error(managed_runtime.repair_message("missing plugin " .. name), 0)
    end
  end
else
  pinned_checkout.ensure(lazy_checkout)
end
vim.opt.rtp:prepend(lazypath)

require("vim-options")
require("lazy").setup({
  lockfile = lockfile,
  root = managed_runtime.path("lazy"),
  install = { missing = not read_only },
  spec = { { import = "plugins" } },
  change_detection = { notify = false },
  headless = vim.env.DOTFILES_NVIM_RUNTIME and { process = false, colors = false } or nil,
  performance = {
    cache = { enabled = false },
    rtp = {
      disabled_plugins = {
        "gzip",
        "tarPlugin",
        "tohtml",
        "tutor",
        "zip",
        "zipPlugin",
      },
    },
  },
})
managed_runtime.activate_site()
