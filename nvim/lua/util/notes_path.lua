local M = {}

local function is_set(v)
  return v ~= nil and v ~= vim.NIL and v ~= ""
end

function M.resolve(uname_fn, env_fn)
  uname_fn = uname_fn or vim.uv.os_uname
  env_fn = env_fn or vim.fn.getenv
  local home = vim.fn.expand("~")
  local uname = uname_fn() or {}
  local sysname = uname.sysname or ""

  local override = env_fn("NOTES_VAULT")
  if is_set(override) then
    return override
  end

  if sysname == "Darwin" then
    return home .. "/Library/Mobile Documents/iCloud~md~obsidian/Documents"
  end

  if sysname:match("Windows") or sysname:match("MINGW") then
    local userprofile = env_fn("USERPROFILE")
    if not is_set(userprofile) then
      userprofile = home
    end
    return userprofile .. "/Notes"
  end

  return home .. "/notes"
end

return M
