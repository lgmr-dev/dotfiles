local M = {}

function M.root()
  local explicit = vim.env.DOTFILES_NVIM_RUNTIME
  if explicit and explicit ~= "" then
    return explicit
  end
  local current = vim.fs.joinpath(vim.fn.stdpath("data"), "dotfiles-runtime", "nvim.sync", "current")
  if vim.uv.fs_lstat(current) then
    return current
  end
  return nil
end

function M.read_only()
  local explicit = vim.env.DOTFILES_NVIM_RUNTIME
  local sync = explicit and explicit ~= "" and vim.env.DOTFILES_NVIM_SYNC == "1"
  return M.root() ~= nil and not sync
end

function M.repair_message(detail)
  return "Managed Neovim runtime: "
    .. detail
    .. ". Run the dotfiles installer and choose Update/Repair for Neovim, then reopen Neovim."
end

function M.path(name)
  return vim.fs.joinpath(M.root() or vim.fn.stdpath("data"), name)
end

function M.activate_site()
  local root = M.root()
  if not root then
    return
  end
  local legacy = vim.fs.joinpath(vim.fn.stdpath("data"), "site")
  vim.opt.rtp:remove({ legacy, vim.fs.joinpath(legacy, "after") })
  vim.opt.rtp:prepend(vim.fs.joinpath(root, "site"))
end

return M
