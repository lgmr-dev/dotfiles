local M = {}

local function runtime_path()
  return assert(vim.env.DOTFILES_NVIM_RUNTIME, "missing managed runtime")
end

local function read_json(path)
  return vim.json.decode(table.concat(vim.fn.readfile(path), "\n"))
end

local function succeeded(result)
  return result.code == 0 and result.signal == 0
end

local function treesitter_options(runtime)
  vim.opt.rtp:prepend(vim.fs.joinpath(runtime, "site"))
  vim.opt.rtp:append(vim.fs.joinpath(runtime, "lazy", "nvim-treesitter"))
  return require("plugins.treesitter")[1].opts
end

local function check_plugins(runtime, config, parallel)
  local function git(path, ...)
    return vim.system({ "git", "--no-optional-locks", "-C", path, ... }, { text = true })
  end
  local plugins = {}
  for name, pin in pairs(read_json(vim.fs.joinpath(config, "lazy-lock.json"))) do
    assert(name:match("^[%w_.-]+$") and pin.commit:match("^%x+$") and #pin.commit == 40, "invalid plugin lock")
    table.insert(plugins, { name = name, commit = pin.commit, path = vim.fs.joinpath(runtime, "lazy", name) })
  end
  for index, plugin in ipairs(plugins) do
    plugin.head = git(plugin.path, "rev-parse", "HEAD")
    plugin.files = git(plugin.path, "diff", "--quiet", "HEAD", "--")
    local earlier = plugins[index - parallel]
    if earlier then
      earlier.head:wait()
      earlier.files:wait()
    end
  end
  for _, plugin in ipairs(plugins) do
    plugin.head, plugin.files = plugin.head:wait(), plugin.files:wait()
  end
  for _, plugin in ipairs(plugins) do
    assert(
      succeeded(plugin.head) and vim.trim(plugin.head.stdout) == plugin.commit,
      "plugin differs from lock: " .. plugin.name
    )
    assert(succeeded(plugin.files), "plugin tracked files changed or are missing: " .. plugin.name)
  end
end

local function check_tools(runtime, config)
  vim.opt.rtp:append(vim.fs.joinpath(runtime, "lazy", "mason.nvim"))
  for _, language in ipairs(treesitter_options(runtime).dotfiles_bundled_parsers) do
    assert(not vim.uv.fs_stat(vim.fs.joinpath(runtime, "site", "parser", language .. ".so")), "bundled parser override")
    assert(not vim.uv.fs_stat(vim.fs.joinpath(runtime, "site", "queries", language)), "bundled query override")
  end
  local tools = require("util.mason_tools").ensure_installed()
  require("util.mason_registry").check_receipts(vim.fs.joinpath(runtime, "mason"), tools, config)
  for _, name in ipairs(tools) do
    local receipt = read_json(vim.fs.joinpath(runtime, "mason", "packages", name, "mason-receipt.json"))
    assert(receipt.name == name, "Mason receipt name differs: " .. name)
    assert(
      type(receipt.links) == "table" and type(receipt.links.bin) == "table",
      "missing Mason command links: " .. name
    )
    for command in pairs(receipt.links.bin) do
      local path = vim.fs.joinpath(runtime, "mason", "bin", command)
      local exists = vim.uv.fs_stat(path) or vim.uv.fs_stat(path .. ".cmd") or vim.uv.fs_stat(path .. ".exe")
      assert(exists, "missing Mason executable: " .. command)
    end
  end
  if vim.fn.has("win32") == 1 then
    for _, command in ipairs({ "gersemi", "clang-format" }) do
      assert(vim.fn.executable(command) == 1, "missing standalone formatter: " .. command)
    end
  end
end

function M.check_parsers(share, shares)
  local runtime = runtime_path()
  for index, language in ipairs(treesitter_options(runtime).dotfiles_parsers) do
    if index % shares == share then
      local path = vim.fs.joinpath(runtime, "site", "parser", language .. ".so")
      assert(vim.uv.fs_stat(path), "missing parser: " .. language)
      assert(vim.treesitter.language.add(language, { path = path }), "cannot load parser: " .. language)
      assert(vim.treesitter.query.get(language, "highlights"), "missing highlights: " .. language)
    end
  end
end

local function check_parsers_in_parallel(shares)
  local rtp = "lua vim.opt.rtp:prepend(vim.env.DOTFILES_NVIM_CONFIG)"
  local checks = {}
  for share = 0, shares - 1 do
    local run = ("+lua require('util.sync_check').run(%d, %d)"):format(share, shares)
    local command = { vim.v.progpath, "--headless", "-i", "NONE", "--cmd", rtp, "--clean", run, "+cquit 1" }
    table.insert(checks, vim.system(command, { text = true }))
  end
  local problems = {}
  for _, check in ipairs(checks) do
    local result = check:wait()
    if not succeeded(result) then
      table.insert(problems, ("code %d, signal %d: %s"):format(result.code, result.signal, vim.trim(result.stderr)))
    end
  end
  assert(#problems == 0, table.concat(problems, "\n"))
end

function M.check()
  local runtime = runtime_path()
  local config = assert(vim.env.DOTFILES_NVIM_CONFIG, "missing configuration root")
  local parallel = math.min(vim.uv.available_parallelism(), 8)
  check_plugins(runtime, config, parallel)
  check_parsers_in_parallel(parallel)
  check_tools(runtime, config)
end

function M.run(share, shares)
  local ok, err = pcall(share and M.check_parsers or M.check, share, shares)
  if not ok then
    vim.api.nvim_err_writeln("dotfiles Neovim check failed: " .. tostring(err))
    vim.cmd("cquit 1")
    return
  end
  print("dotfiles Neovim runtime verified")
  vim.cmd("qa")
end

return M
